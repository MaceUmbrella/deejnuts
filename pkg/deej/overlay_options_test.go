package deej

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestOverlayAutomationsDefaults(t *testing.T) {
	a := automationsFromMap(map[string]string{})
	if a.OverlayShow != "moved" || a.OverlayDirection != "horizontal" || a.OverlaySpacing != 0 {
		t.Fatalf("defaults: %+v", a)
	}
}

func TestOverlayAutomationsParseAndClamp(t *testing.T) {
	a := automationsFromMap(map[string]string{
		"volume_overlay_show": "ALL", "volume_overlay_direction": " Vertical ", "volume_overlay_spacing": "10",
	})
	if a.OverlayShow != "all" || a.OverlayDirection != "vertical" || a.OverlaySpacing != 10 {
		t.Fatalf("parsed: %+v", a)
	}

	for in, want := range map[string]int{"99": 24, "-5": 0, "abc": 0, "24": 24} {
		if got := automationsFromMap(map[string]string{"volume_overlay_spacing": in}).OverlaySpacing; got != want {
			t.Errorf("spacing %q: got %d, want %d", in, got, want)
		}
	}

	bad := automationsFromMap(map[string]string{"volume_overlay_show": "x", "volume_overlay_direction": "diagonal"})
	if bad.OverlayShow != "moved" || bad.OverlayDirection != "horizontal" {
		t.Errorf("unknown values must fall back: %+v", bad)
	}
}

func TestParseShortNameAndHide(t *testing.T) {
	got := parseSliderOptions(map[string]interface{}{
		"0": map[string]interface{}{"short_name": "  G  "},
		"1": map[string]interface{}{"hide_in_popup": true},
		"2": map[string]interface{}{"name": "Music", "short_name": "ABCDEFGHIJKLMNOP"},
		"3": map[string]interface{}{"hide_in_popup": false},
	})
	if got[0].ShortName != "G" || got[0].Name != "" {
		t.Errorf("slider 0: %+v", got[0])
	}
	if !got[1].HideInPopup {
		t.Errorf("slider 1: %+v", got[1])
	}
	if got[2].Name != "Music" || got[2].ShortName != "ABCDEFGHIJKL" {
		t.Errorf("slider 2: %+v", got[2])
	}
	if _, ok := got[3]; ok {
		t.Errorf("an empty option must be dropped: %+v", got[3])
	}
}

func TestOverlayOptionsRoundTrip(t *testing.T) {
	auto := defaultAutomations()
	auto.OverlayShow, auto.OverlayDirection, auto.OverlaySpacing = "all", "vertical", 99

	out, err := applyEditableConfig([]byte("# test\n"), EditableConfig{
		Sliders:     [][]string{{"master"}, {"spotify.exe"}},
		COMPort:     "auto",
		BaudRate:    9600,
		Automations: auto,
		SliderOptions: map[string]SliderOption{
			"0": {Name: "Games", ShortName: "G"},
			"1": {HideInPopup: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var parsed struct {
		Automations   map[string]string                 `yaml:"automations"`
		SliderOptions map[string]map[string]interface{} `yaml:"slider_options"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	back := automationsFromMap(parsed.Automations)
	if back.OverlayShow != "all" || back.OverlayDirection != "vertical" || back.OverlaySpacing != 24 {
		t.Errorf("automations: %+v\n%s", back, out)
	}

	raw := map[string]interface{}{}
	for k, v := range parsed.SliderOptions {
		raw[k] = v
	}
	opts := parseSliderOptions(raw)
	if opts[0].Name != "Games" || opts[0].ShortName != "G" || opts[0].HideInPopup {
		t.Errorf("slider 0: %+v\n%s", opts[0], out)
	}
	if !opts[1].HideInPopup {
		t.Errorf("slider 1: %+v\n%s", opts[1], out)
	}
	if !strings.Contains(string(out), "short_name: G") {
		t.Errorf("short_name missing:\n%s", out)
	}
}

func TestChoosePopupTitle(t *testing.T) {
	if got := choosePopupTitle(SliderOption{ShortName: "G"}, "Slider 1 · Games"); got != "G" {
		t.Errorf("short name must win: %q", got)
	}
	if got := choosePopupTitle(SliderOption{Name: "Games"}, "Games"); got != "Games" {
		t.Errorf("no short name: %q", got)
	}
}


func TestModeRowTextAndTitle(t *testing.T) {
	if got := modeRowText("Games", false); got != "Games" {
		t.Fatalf("got %q", got)
	}
	if got := modeRowText("Games", true); got != "Games (locked)" {
		t.Fatalf("got %q", got)
	}
	if got := modeRowTitle(SliderOption{}); got != "Mode" {
		t.Fatalf("got %q", got)
	}
	if got := modeRowTitle(SliderOption{ShortName: "M1"}); got != "M1" {
		t.Fatalf("got %q", got)
	}
}

func TestOverlayLookParsing(t *testing.T) {
	for in, want := range map[string]string{"": "deej", "deej": "deej", " Mac ": "mac", "WINDOWS": "windows", "linux": "linux", "bogus": "deej"} {
		if got := overlayLookOrDefault(in); got != want {
			t.Errorf("overlayLookOrDefault(%q) = %q, want %q", in, got, want)
		}
	}
	if a := defaultAutomations(); a.OverlayLook != "deej" {
		t.Errorf("default look = %q", a.OverlayLook)
	}
	if a := automationsFromMap(map[string]string{"volume_overlay_look": "Linux"}); a.OverlayLook != "linux" {
		t.Errorf("look from config = %q", a.OverlayLook)
	}
}
