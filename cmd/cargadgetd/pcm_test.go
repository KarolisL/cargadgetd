package main

import (
	"testing"
	"time"
)

func TestAudioStampFollowsSamplesAndGap(t *testing.T) {
	p := &pcmOut{rate: 48000}
	p.videoTS.Store(1000)
	if got := p.stamp(); got != 1000 {
		t.Fatalf("origin %d", got)
	}
	p.noteSent(2048)
	if got, want := p.stamp(), uint64(1000)+2048*1_000_000/48000; got != want {
		t.Fatalf("after samples %d want %d", got, want)
	}
	p.addGap(2 * time.Second)
	// A second chunk does not re-read the video clock. The stamp is the
	// total sample count, so two chunks are one division, not two.
	p.videoTS.Store(9_000_000)
	p.noteSent(2048)
	want := uint64(1000) + 2_000_000 + 4096*1_000_000/48000
	if got := p.stamp(); got != want {
		t.Fatalf("video clock leaked %d want %d", got, want)
	}
}
