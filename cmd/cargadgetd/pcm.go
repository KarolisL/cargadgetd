package main

import (
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/session"
	"github.com/cargadgetd/cargadgetd/internal/shell"
)

type pcmOut struct {
	md       *session.MD
	ui       *shell.Shell
	usb      bool
	want     bool
	tick     time.Duration
	channels int
	rate     int
	buf      []int16
	dump     *pcmDumper

	mu     sync.Mutex
	origin uint64
	gapUs  uint64
	sent   uint64
	tsInit bool
	opened atomic.Bool
	openMu sync.Mutex

	videoTS atomic.Uint64
	kick    chan struct{}
}

func newPCMOut(md *session.MD, ui *shell.Shell, usb, want bool, tick time.Duration, channels, rate int, buf []int16) *pcmOut {
	return &pcmOut{
		md: md, ui: ui, usb: usb, want: want, tick: tick,
		channels: channels, rate: rate, buf: buf,
		dump: newPCMDumper("usb"),
		kick: make(chan struct{}, 1),
	}
}

func (p *pcmOut) close() { p.dump.close() }

func (p *pcmOut) arm() {
	p.ui.Mixer().SetOnPlay(func() {
		p.kickOpen()
	})
	go func() {
		for {
			select {
			case <-p.md.Done():
				return
			case <-p.kick:
				p.ensureOpen()
				if p.usb {
					p.drainUSB()
				}
			}
		}
	}()
}

func (p *pcmOut) kickOpen() {
	if !p.want {
		return
	}
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

func (p *pcmOut) ensureOpen() {
	if !p.want {
		return
	}
	p.openMu.Lock()
	defer p.openMu.Unlock()
	if p.opened.Load() {
		return
	}
	if p.usb {
		_ = p.md.WaitVideoAcked(2 * time.Second)
	}
	if err := p.md.OpenAudio(); err != nil {
		log.Printf("audio: open failed: %v", err)
		return
	}
	p.opened.Store(true)
	p.mu.Lock()
	p.tsInit = false
	p.sent = 0
	p.gapUs = 0
	p.mu.Unlock()
	log.Printf("audio: opened (silence until an app plays)")
}

// blocked is a call or a focus loss after the channel is open. PCM must not
// go out, and whatever is queued is dropped so it is not flushed later.
func (p *pcmOut) blocked() bool {
	if p.md.CallHeld() {
		return true
	}
	return p.opened.Load() && !p.md.AudioFocusGranted()
}

func (p *pcmOut) withVideo(ts uint64) {
	if p.usb || !p.want {
		return
	}
	if p.blocked() {
		p.ui.Mixer().Clear()
		return
	}
	if !p.opened.Load() || !p.md.AudioFocusGranted() {
		return
	}
	if !p.ui.Mixer().Mix(p.buf) {
		return
	}
	p.dump.write(p.buf, p.channels, p.rate)
	if err := p.md.SendPCM(ts, shell.PCM16LE(p.buf)); err != nil {
		p.ui.Mixer().Restore(p.buf)
		log.Printf("send pcm: %v", err)
	}
}

// startUSB registers the session wake. Samples, not a ticker, drive sends.
func (p *pcmOut) startUSB() {
	if !p.usb || !p.want {
		return
	}
	p.md.SetAudioWake(p.kickOpen)
}

func (p *pcmOut) drainUSB() {
	if !p.want {
		return
	}
	for {
		if p.blocked() {
			p.ui.Mixer().Clear()
			return
		}
		if !p.opened.Load() || !p.md.AudioFocusGranted() {
			return
		}
		if !p.awaitSlot() {
			return
		}
		if p.blocked() {
			p.ui.Mixer().Clear()
			return
		}
		if !p.ui.Mixer().Mix(p.buf) {
			return
		}
		ts := p.stamp()
		err := p.md.SendPCM(ts, shell.PCM16LE(p.buf))
		if err != nil {
			p.ui.Mixer().Restore(p.buf)
			if errors.Is(err, session.ErrNoAudioCredit) {
				p.addGap(p.tick + 20*time.Millisecond)
				p.md.AbandonAudioCredit("audio drain")
				continue
			}
			log.Printf("send pcm: %v", err)
			return
		}
		p.dump.write(p.buf, p.channels, p.rate)
		frames := 0
		if p.channels > 0 {
			frames = len(p.buf) / p.channels
		}
		p.noteSent(frames)
	}
}

// awaitSlot keeps two PCM messages in flight. A wait past one chunk of the
// usual ack is a gap in the sample clock. A wait that still times out drops
// the stuck credit and retries the same samples.
func (p *pcmOut) awaitSlot() bool {
	if p.md.AudioInFlight() < int(session.MaxUSBAudioInFlight) {
		return true
	}
	budget := p.tick + 20*time.Millisecond
	if budget < 20*time.Millisecond {
		budget = 20 * time.Millisecond
	}
	err := p.md.WaitAudioCredit(budget)
	if err == nil {
		return true
	}
	if !errors.Is(err, session.ErrNoAudioCredit) {
		return false
	}
	start := time.Now()
	err = p.md.WaitAudioCredit(2 * time.Second)
	p.addGap(time.Since(start))
	if err == nil {
		return true
	}
	if errors.Is(err, session.ErrNoAudioCredit) {
		p.md.AbandonAudioCredit("audio drain")
		return true
	}
	return false
}

// stamp is origin + stalled time + samples already on the wire.
// origin is the video timestamp of the first chunk that was sent.
func (p *pcmOut) stamp() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.tsInit {
		p.origin = p.videoTS.Load()
		p.tsInit = true
		log.Printf("audio clock sync: origin=%d (video ts)", p.origin)
	}
	rate := p.rate
	if rate < 1 {
		rate = 48000
	}
	return p.origin + p.gapUs + p.sent*1_000_000/uint64(rate)
}

func (p *pcmOut) noteSent(frames int) {
	if frames <= 0 {
		return
	}
	p.mu.Lock()
	p.sent += uint64(frames)
	p.mu.Unlock()
}

func (p *pcmOut) addGap(d time.Duration) {
	us := d / time.Microsecond
	if us <= 0 {
		return
	}
	p.mu.Lock()
	p.gapUs += uint64(us)
	total := p.gapUs
	p.mu.Unlock()
	log.Printf("audio clock gap +%s (total %dµs)", d.Round(time.Millisecond), total)
}
