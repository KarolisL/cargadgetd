package loopback

import (
	"os"
	"sort"
	"strings"
)

// Route override, written by the "Audio output" app (harbour-audioout).
// The file holds one word:
//
//	auto       (or no file) a connected Bluetooth sink wins, else the car
//	car        music goes to the capture sink even with Bluetooth connected
//	phone      keep music on the phone speaker
//	bluetooth  keep music on a connected Bluetooth sink
//
// It lives in the user's runtime dir, so it resets on reboot.
const routeFile = "cargadgetd-route"

func routePath() string {
	if d := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); d != "" {
		return d + "/" + routeFile
	}
	return "/run/user/100000/" + routeFile
}

func parseRoute(text string) string {
	switch r := strings.TrimSpace(text); r {
	case "car", "phone", "bluetooth":
		return r
	}
	return "auto"
}

func readRoute() string {
	b, err := os.ReadFile(routePath())
	if err != nil {
		return "auto"
	}
	return parseRoute(string(b))
}

// routeSink is the sink a non-car route keeps music on, or "" when that
// output is not there (e.g. Bluetooth disconnected); then the car wins.
func routeSink(route string, sinks map[string]string) string {
	names := make([]string, 0, len(sinks))
	for _, n := range sinks {
		names = append(names, n)
	}
	sort.Strings(names)
	switch route {
	case "bluetooth", "auto":
		for _, n := range names {
			if strings.HasPrefix(n, "bluez_sink.") {
				return n
			}
		}
	case "phone":
		for _, want := range []string{"sink.deep_buffer", "sink.primary_output"} {
			for _, n := range names {
				if n == want {
					return n
				}
			}
		}
	}
	return ""
}
