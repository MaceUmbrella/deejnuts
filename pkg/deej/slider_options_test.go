package deej

import "testing"

func TestSliderVolume(t *testing.T) {
	cc := &CanonicalConfig{SliderCurve: curveLinear}
	if got := cc.sliderVolume(0, 0.5); got != 0.5 {
		t.Errorf("linear: got %v", got)
	}

	cc.SliderCurve = curveLog
	if got := cc.sliderVolume(2, 0.5); got != 0.25 {
		t.Errorf("log: got %v", got)
	}

	cc.SliderCurve = curveLinear
	cc.SliderDeadzone = 10
	for _, c := range []struct{ in, want float32 }{{0.05, 0}, {0.95, 1}, {0.5, 0.5}} {
		if got := cc.sliderVolume(3, c.in); got != c.want {
			t.Errorf("deadzone at %v: got %v, want %v", c.in, got, c.want)
		}
	}

	cc.SliderDeadzone = 0
	cc.InvertSliders = true
	if got := cc.sliderVolume(0, 0.2); got != 0.8 {
		t.Errorf("global invert: got %v", got)
	}
}

func TestOldPerSliderOptionsIgnored(t *testing.T) {
	got := parseSliderOptions(map[string]interface{}{
		"0": map[string]interface{}{"name": "Games", "curve": "log", "invert": true},
		"1": map[string]interface{}{"curve": "exp"},
	})
	if len(got) != 1 || got[0].Name != "Games" {
		t.Fatalf("got %+v", got)
	}
}

func TestNewerVersion(t *testing.T) {
	if !newerVersion("v1.4.0", "v1.3.0") || newerVersion("v1.3.0", "v1.3.0") || newerVersion("v1.2.9", "v1.3") || newerVersion("v2.0.0", "") {
		t.Fatal("version comparison is wrong")
	}
	if !newerVersion("v1.10.0", "v1.9.3") {
		t.Fatal("numeric comparison is wrong")
	}
}

func TestShouldNotifyUpdate(t *testing.T) {
	cases := []struct {
		latest, notified, skipped string
		want                      bool
	}{
		{"v1.5.0", "", "", true},
		{"v1.5.0", "v1.5.0", "", false},      // already shown once
		{"v1.5.1", "v1.5.0", "", true},       // newer version shows again
		{"v1.5.0", "", "v1.5.0", false},      // skipped
		{"v1.5.0", "", "v1.6.0", false},      // older than the skipped one
		{"v1.6.0", "v1.5.0", "v1.5.0", true}, // newer than the skipped one
		{"", "", "", false},
	}
	for _, c := range cases {
		if got := shouldNotifyUpdate(c.latest, c.notified, c.skipped); got != c.want {
			t.Errorf("shouldNotifyUpdate(%q, %q, %q) = %v, want %v", c.latest, c.notified, c.skipped, got, c.want)
		}
	}
}
