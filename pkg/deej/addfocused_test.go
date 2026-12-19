package deej

import (
	"reflect"
	"testing"
)

func TestForegroundExe(t *testing.T) {
	cases := []struct {
		names []string
		want  string
	}{
		{[]string{"Chrome.exe"}, "chrome.exe"},
		{[]string{"explorer.exe"}, ""},
		{[]string{"ApplicationFrameHost.exe", "Calculator.exe"}, "calculator.exe"},
		{[]string{"deej.exe"}, ""},
		{[]string{"SearchHost.exe", "StartMenuExperienceHost.exe"}, ""},
		{[]string{"System"}, ""},
		{[]string{" "}, ""},
		{nil, ""},
	}
	for _, c := range cases {
		if got := foregroundExe(c.names); got != c.want {
			t.Errorf("foregroundExe(%v) = %q, want %q", c.names, got, c.want)
		}
	}
}

func TestAddTargetToSlider(t *testing.T) {
	in := [][]string{{"master"}, {"Spotify.exe"}}
	out, added, err := addTargetToSlider(in, 1, "chrome.exe")
	if err != nil || !added || !reflect.DeepEqual(out[1], []string{"Spotify.exe", "chrome.exe"}) {
		t.Fatalf("add: %v %v %v", out, added, err)
	}
	if len(in[1]) != 1 {
		t.Error("the input must not change")
	}
	// duplicate, any case
	_, added, err = addTargetToSlider(out, 1, "SPOTIFY.EXE")
	if err != nil || added {
		t.Errorf("duplicate: added=%v err=%v", added, err)
	}
	// first slider
	out, added, _ = addTargetToSlider(in, 0, "x.exe")
	if !added || !reflect.DeepEqual(out[0], []string{"master", "x.exe"}) {
		t.Errorf("first slider: %v", out)
	}
	// slider that does not exist, empty exe, mode slider
	if _, _, err = addTargetToSlider(in, 5, "x.exe"); err == nil {
		t.Error("missing slider must fail")
	}
	if _, _, err = addTargetToSlider(in, 0, " "); err == nil {
		t.Error("empty exe must fail")
	}
	if _, _, err = addTargetToSlider([][]string{{modeSliderTarget}}, 0, "x.exe"); err == nil {
		t.Error("mode slider must fail")
	}
}

func TestSliderDisplayName(t *testing.T) {
	ec := defaultEditableConfig()
	ec.SliderOptions = map[string]SliderOption{"1": {Name: "Games"}}
	if sliderDisplayName(ec, 0) != "Slider 1" || sliderDisplayName(ec, 1) != "Games" {
		t.Error("names")
	}
}
