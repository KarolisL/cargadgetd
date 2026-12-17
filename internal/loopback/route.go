package loopback

import (
	"os"
	"sort"
	"strings"
)

// Route override, written by the "Audio output" app (harbour-audioout).
// The file holds one word:
//
//	car        (or no file) music goes to the capture sink, as before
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
	case "phone", "bluetooth":
		return r
	}
	return "car"
}

func readRoute() string {
	b, err := os.ReadFile(routePath())
	if err != nil {
		return "car"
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
	case "bluetooth":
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
