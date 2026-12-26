package gps

import (
	"embed"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed routes/*.txt
var routeFS embed.FS

const defaultMockRoute = "Katowice_1"

var (
	mockMu    sync.Mutex
	mockRoute = defaultMockRoute
)

func SelectMockRoute(name string) {
	mockMu.Lock()
	mockRoute = NormalizeMockRoute(name)
	mockMu.Unlock()
}

func MockRoutes() []string {
	ents, err := fs.ReadDir(routeFS, "routes")
	if err != nil {
		return []string{defaultMockRoute}
	}
	var ids []string
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".txt") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(name, ".txt"))
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return []string{defaultMockRoute}
	}
	return ids
}

func MockRouteLabels() string {
	return strings.Join(MockRoutes(), ",")
}

func NormalizeMockRoute(name string) string {
	name = strings.TrimSpace(name)
	for _, id := range MockRoutes() {
		if strings.EqualFold(name, id) {
			return id
		}
	}
	return defaultMockRoute
}

type mockPt struct {
	lat, lon float64
	dt       time.Duration // time to the next point
	at       time.Duration // elapsed when this point is reached
}

type mockPath struct {
	duration time.Duration
	pts      []mockPt
}

type mockSource struct {
	start time.Time
	path  mockPath
	err   string
}

func openMock() Source {
	mockMu.Lock()
	name := mockRoute
	mockMu.Unlock()
	path, err := loadMockRoute(name)
	if err != nil {
		path, err = loadMockRoute(defaultMockRoute)
	}
	s := &mockSource{start: time.Now(), path: path}
	if err != nil {
		s.err = err.Error()
	}
	return s
}

func loadMockRoute(name string) (mockPath, error) {
	b, err := routeFS.ReadFile("routes/" + name + ".txt")
	if err != nil {
		return mockPath{}, err
	}
	return parseMockRoute(string(b))
}

func parseMockRoute(text string) (mockPath, error) {
	var p mockPath
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return mockPath{}, fmt.Errorf("bad route line %q", line)
		}
		lat, err1 := strconv.ParseFloat(fields[0], 64)
		lon, err2 := strconv.ParseFloat(fields[1], 64)
		ms, err3 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil || err3 != nil || ms < 0 {
			return mockPath{}, fmt.Errorf("bad route line %q", line)
		}
		p.pts = append(p.pts, mockPt{lat: lat, lon: lon, dt: time.Duration(ms) * time.Millisecond})
	}
	if len(p.pts) < 2 {
		return mockPath{}, fmt.Errorf("short mock route")
	}
	var elapsed time.Duration
	for i := 0; i < len(p.pts)-1; i++ {
		if p.pts[i].dt <= 0 {
			return mockPath{}, fmt.Errorf("missing step time")
		}
		p.pts[i].at = elapsed
		elapsed += p.pts[i].dt
	}
	p.pts[len(p.pts)-1].at = elapsed
	p.pts[len(p.pts)-1].dt = 0
	p.duration = elapsed
	if p.duration <= 0 {
		return mockPath{}, fmt.Errorf("empty mock route")
	}
	return p, nil
}

func (p mockPath) at(elapsed time.Duration) Fix {
	if p.duration <= 0 || len(p.pts) < 2 {
		return Fix{Err: "no mock route"}
	}
	t := elapsed % p.duration
	if t < 0 {
		t += p.duration
	}
	i := 0
	for i < len(p.pts)-2 && p.pts[i+1].at <= t {
		i++
	}
	a, b := p.pts[i], p.pts[i+1]
	frac := 0.0
	if a.dt > 0 {
		frac = float64(t-a.at) / float64(a.dt)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
	}
	meters := haversine(a.lat, a.lon, b.lat, b.lon)
	kmh := 0
	if a.dt > 0 && meters > 0.5 {
		kmh = int(math.Round(meters / a.dt.Seconds() * 3.6))
	}
	course := 0.0
	hasCourse := false
	if meters > 0.5 {
		course = bearingDeg(point{lat: a.lat, lon: a.lon}, point{lat: b.lat, lon: b.lon})
		hasCourse = true
	} else {
		for j := i - 1; j >= 0; j-- {
			if haversine(p.pts[j].lat, p.pts[j].lon, p.pts[j+1].lat, p.pts[j+1].lon) > 0.5 {
				course = bearingDeg(point{lat: p.pts[j].lat, lon: p.pts[j].lon}, point{lat: p.pts[j+1].lat, lon: p.pts[j+1].lon})
				hasCourse = true
				break
			}
		}
	}
	return Fix{
		Kmh: kmh, HasSpeed: true,
		HasPos:    true,
		Lat:       a.lat + (b.lat-a.lat)*frac,
		Lon:       a.lon + (b.lon-a.lon)*frac,
		AccM:      5,
		HasCourse: hasCourse,
		Course:    course,
	}
}

func (s *mockSource) Snapshot() Fix {
	if s.err != "" {
		return Fix{Err: s.err}
	}
	return s.path.at(time.Since(s.start))
}

func (s *mockSource) Close() {}
