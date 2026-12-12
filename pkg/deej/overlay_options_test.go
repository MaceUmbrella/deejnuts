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

func TestOverlayLookAliasesAndPercent(t *testing.T) {
	for in, want := range map[string]string{
		"": "auto", "bogus": "auto", "AUTO": "auto", "deej": "deej", " Mac ": "macos", "windows": "windows11", "Linux": "gnome",
		"windows11": "windows11", "windows10": "windows10", "macos": "macos", "macos-classic": "macos-classic",
		"gnome": "gnome", "kde": "kde", "cinnamon": "cinnamon", "steam": "steam",
	} {
		if got := overlayLookOrDefault(in); got != want {
			t.Errorf("overlayLookOrDefault(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"": "auto", "on": "on", " OFF ": "off", "x": "auto"} {
		if got := overlayPercentOrDefault(in); got != want {
			t.Errorf("overlayPercentOrDefault(%q) = %q, want %q", in, got, want)
		}
	}
	a := defaultAutomations()
	if a.OverlayLook != "auto" || a.OverlayPercent != "auto" || a.OverlayPosition != "auto" {
		t.Errorf("defaults: %+v", a)
	}
	b := automationsFromMap(map[string]string{"volume_overlay_percent": "on", "volume_overlay_position": "auto"})
	if b.OverlayPercent != "on" || b.OverlayPosition != "auto" {
		t.Errorf("from config: %+v", b)
	}
	if overlayPositionOrDefault("nonsense") != "auto" {
		t.Error("an unknown position must give auto")
	}
}

func TestDetectSystemLook(t *testing.T) {
	const bazzite = "NAME=Bazzite\nID=bazzite\nID_LIKE=\"fedora\"\n"
	cases := []struct{ goos, rel, xdg, mac, want string }{
		{"windows", "26100", "", "", "windows11"},
		{"windows", "22000", "", "", "windows11"},
		{"windows", "19045", "", "", "windows10"},
		{"windows", "", "", "", "windows10"},
		{"darwin", "", "", "15.1", "macos"},
		{"darwin", "", "", "26.0", "macos"},
		{"darwin", "", "", "10.15.7", "macos-classic"},
		{"darwin", "", "", "", "macos"},
		{"linux", "", "KDE", "", "kde"},
		{"linux", "", "ubuntu:GNOME", "", "gnome"},
		{"linux", "", "GNOME", "", "gnome"},
		{"linux", "", "X-Cinnamon", "", "cinnamon"},
		{"linux", "", "gamescope", "", "steam"},
		{"linux", "ID=steamos\n", "", "", "steam"},
		{"linux", bazzite, "KDE", "", "kde"},
		{"linux", bazzite, "", "", "kde"},
		{"linux", bazzite + "VARIANT_ID=silverblue-gnome\n", "GNOME", "", "gnome"},
		{"linux", "", "XFCE", "", "gnome"},
		{"linux", "", "", "", "gnome"},
	}
	for _, c := range cases {
		if got := detectSystemLook(c.goos, c.rel, c.xdg, c.mac); got != c.want {
			t.Errorf("detectSystemLook(%q, %q, %q, %q) = %q, want %q", c.goos, c.rel, c.xdg, c.mac, got, c.want)
		}
	}
	if !overlayLookNames[systemLook()] || systemLook() == overlayLookAuto {
		t.Errorf("systemLook() = %q", systemLook())
	}
}
