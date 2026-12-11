package deej

import (
	"strings"
	"testing"
)

func TestNextOutput(t *testing.T) {
	devs := []OutputDevice{{"a", "Speakers (X)"}, {"b", "Headphones (Y)"}, {"c", "Monitor (Z)"}}

	if got, _ := nextOutput(devs, "a", nil); got.ID != "b" {
		t.Errorf("all devices: got %v", got)
	}
	if got, _ := nextOutput(devs, "c", nil); got.ID != "a" {
		t.Errorf("wrap: got %v", got)
	}
	if got, _ := nextOutput(devs, "b", []string{"speakers (x)", "headphones (y)"}); got.ID != "a" {
		t.Errorf("allowed list wrap: got %v", got)
	}
	// current device not in the allowed list: first allowed one
	if got, _ := nextOutput(devs, "c", []string{"Headphones (Y)", "Speakers (X)"}); got.ID != "a" {
		t.Errorf("outside list: got %v", got)
	}
	// list matches nothing: all devices
	if got, _ := nextOutput(devs, "a", []string{"Gone"}); got.ID != "b" {
		t.Errorf("no match: got %v", got)
	}
	if _, ok := nextOutput(nil, "a", nil); ok {
		t.Error("empty list must report not found")
	}
}

func TestAudioOutputYAML(t *testing.T) {
	ec := EditableConfig{Sliders: [][]string{{"master"}}, BaudRate: 9600, AudioOutput: AudioOutput{Devices: []string{"Speakers (X)", " "}},
		Hotkeys: Hotkeys{SwitchOutput: "Ctrl+Shift+O"}}
	out, err := applyEditableConfig([]byte("com_port: auto\n"), ec)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{"audio_output:", "- Speakers (X)", "switch_output: ctrl+shift+o"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	empty, _ := applyEditableConfig([]byte(""), EditableConfig{Sliders: [][]string{{"master"}}, BaudRate: 9600})
	if !strings.Contains(string(empty), "devices: []") {
		t.Errorf("empty list not written as []:\n%s", empty)
	}
}
