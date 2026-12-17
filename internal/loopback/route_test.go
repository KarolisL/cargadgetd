package loopback

import "testing"

func TestParseRoute(t *testing.T) {
	for in, want := range map[string]string{
		"": "auto", "car\n": "car", "auto": "auto", "phone\n": "phone", " bluetooth ": "bluetooth", "junk": "auto",
	} {
		if got := parseRoute(in); got != want {
			t.Errorf("parseRoute(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRouteSink(t *testing.T) {
	sinks := map[string]string{
		"0": "sink.primary_output", "1": "sink.deep_buffer", "3": "sink.null",
		"22": "bluez_sink.A0_0C_E2_3C_47_07.a2dp_sink",
	}
	if got := routeSink("phone", sinks); got != "sink.deep_buffer" {
		t.Errorf("phone -> %q", got)
	}
	if got := routeSink("bluetooth", sinks); got != "bluez_sink.A0_0C_E2_3C_47_07.a2dp_sink" {
		t.Errorf("bluetooth -> %q", got)
	}
	if got := routeSink("auto", sinks); got != "bluez_sink.A0_0C_E2_3C_47_07.a2dp_sink" {
		t.Errorf("auto with Bluetooth -> %q", got)
	}
	delete(sinks, "22")
	if got := routeSink("auto", sinks); got != "" {
		t.Errorf("auto without Bluetooth -> %q, want empty (car)", got)
	}
	if got := routeSink("bluetooth", sinks); got != "" {
		t.Errorf("bluetooth without a bluez sink -> %q, want empty", got)
	}
	if got := routeSink("car", sinks); got != "" {
		t.Errorf("car -> %q, want empty", got)
	}
}
