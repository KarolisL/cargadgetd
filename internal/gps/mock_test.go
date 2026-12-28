package gps

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestParseKatowice1(t *testing.T) {
	b, err := os.ReadFile("routes/Katowice_1.txt")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseMockRoute(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.pts) != 194 {
		t.Fatalf("pts %d", len(p.pts))
	}
	if p.duration < 350*time.Second || p.duration > 380*time.Second {
		t.Fatalf("duration %s", p.duration)
	}
	slow, fast, holds := 1000, 0, 0
	for i := 0; i < len(p.pts)-1; i++ {
		f := p.at(p.pts[i].at)
		if f.Kmh < slow {
			slow = f.Kmh
		}
		if f.Kmh > fast {
			fast = f.Kmh
		}
		if f.Kmh == 0 {
			holds++
		}
	}
	if slow != 0 || fast < 40 || holds < 4 {
		t.Fatalf("speed %d..%d holds %d", slow, fast, holds)
	}
}

func TestMockInterpolateAndLoop(t *testing.T) {
	p, err := loadMockRoute("Katowice_1")
	if err != nil {
		t.Fatal(err)
	}
	start := p.at(0)
	if !start.HasPos || math.Abs(start.Lat-p.pts[0].lat) > 1e-9 || math.Abs(start.Lon-p.pts[0].lon) > 1e-9 {
		t.Fatalf("start %+v", start)
	}
	midAt := p.duration / 2
	mid := p.at(midAt)
	if !mid.HasPos || (math.Abs(mid.Lat-start.Lat) < 1e-6 && math.Abs(mid.Lon-start.Lon) < 1e-6) {
		t.Fatalf("mid %+v", mid)
	}
	end := p.at(p.duration - time.Millisecond)
	last := p.pts[len(p.pts)-1]
	if haversine(end.Lat, end.Lon, last.lat, last.lon) > 20 {
		t.Fatalf("near end %+v last %.8f %.8f", end, last.lat, last.lon)
	}
	wrap := p.at(p.duration)
	if math.Abs(wrap.Lat-start.Lat) > 1e-9 || math.Abs(wrap.Lon-start.Lon) > 1e-9 {
		t.Fatalf("wrap %+v start %+v", wrap, start)
	}
	again := p.at(p.duration + midAt)
	if math.Abs(again.Lat-mid.Lat) > 1e-9 || math.Abs(again.Lon-mid.Lon) > 1e-9 {
		t.Fatalf("second lap %+v mid %+v", again, mid)
	}
}

func TestMockStopHoldsPosition(t *testing.T) {
	p, err := parseMockRoute("50 19 1000\n50.001 19 5000\n50.001 19 0\n")
	if err != nil {
		t.Fatal(err)
	}
	move := p.at(500 * time.Millisecond)
	if move.Kmh < 100 {
		t.Fatalf("move %+v", move)
	}
	stop := p.at(2 * time.Second)
	if stop.Kmh != 0 || math.Abs(stop.Lat-50.001) > 1e-9 || math.Abs(stop.Lon-19) > 1e-9 {
		t.Fatalf("stop %+v", stop)
	}
	if !stop.HasCourse {
		t.Fatal("stop lost course")
	}
}

func TestNormalizeMockRoute(t *testing.T) {
	if NormalizeMockRoute("") != "Katowice_1" || NormalizeMockRoute("nope") != "Katowice_1" {
		t.Fatal(NormalizeMockRoute(""))
	}
	if NormalizeMockRoute("katowice_1") != "Katowice_1" {
		t.Fatal(NormalizeMockRoute("katowice_1"))
	}
	if MockRouteLabels() != "Katowice_1" {
		t.Fatal(MockRouteLabels())
	}
}
