package deej

import (
	"reflect"
	"strings"
	"testing"
)

const originalDeejConfig = `
slider_mapping:
  0: master
  1: chrome.exe
  2:
    - pathofexile_x64.exe
    - rocketleague.exe
  3: deej.unmapped
  4: mic

invert_sliders: false
com_port: COM4
baud_rate: 9600
noise_reduction: default
`

func TestMergeDeejConfig(t *testing.T) {
	cur := defaultEditableConfig()
	cur.Hotkeys.Pause = "ctrl+alt+p"
	cur.InvertSliders = true

	got, taken, err := mergeDeejConfig(cur, []byte(originalDeejConfig))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"master"}, {"chrome.exe"}, {"pathofexile_x64.exe", "rocketleague.exe"}, {"deej.unmapped"}, {"mic"}}
	if !reflect.DeepEqual(got.Sliders, want) {
		t.Fatalf("sliders = %v, want %v", got.Sliders, want)
	}
	if got.InvertSliders || got.COMPort != "COM4" || got.BaudRate != 9600 || got.NoiseReduction != "default" {
		t.Fatalf("board keys wrong: %+v", got)
	}
	if got.Hotkeys.Pause != "ctrl+alt+p" {
		t.Fatal("other settings must stay")
	}
	if len(taken) != 5 {
		t.Fatalf("taken = %v", taken)
	}
}

func TestMergeDeejConfigGapsAndPartial(t *testing.T) {
	cur := defaultEditableConfig()
	cur.COMPort = "COM9"
	got, taken, err := mergeDeejConfig(cur, []byte("slider_mapping:\n  0: master\n  2: mic\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sliders) != 3 || len(got.Sliders[1]) != 0 || got.COMPort != "COM9" || len(taken) != 1 {
		t.Fatalf("got %v %v %v", got.Sliders, got.COMPort, taken)
	}
}

func TestMergeDeejConfigErrors(t *testing.T) {
	tests := []struct{ name, yaml, msg string }{
		{"no known key", "theme: dark\n", "no deej settings"},
		{"not yaml", "a: [b\n", "not valid YAML"},
		{"bad slider number", "slider_mapping:\n  64: master\n", "0 to 63"},
		{"negative slider", "slider_mapping:\n  -1: master\n", "0 to 63"},
		{"empty target", "slider_mapping:\n  0: \"\"\n", "empty app name"},
		{"empty list item", "slider_mapping:\n  0: [\"\"]\n", "empty app name"},
		{"null target", "slider_mapping:\n  0:\n", "needs an app name"},
		{"bad noise", "noise_reduction: loud\n", "noise_reduction"},
		{"bad baud", "baud_rate: fast\n", "baud_rate"},
		{"bad invert", "invert_sliders: maybe\n", "invert_sliders"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := mergeDeejConfig(defaultEditableConfig(), []byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.msg) {
				t.Fatalf("err = %v, want %q", err, tc.msg)
			}
		})
	}
}
