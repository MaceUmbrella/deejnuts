package deej

import (
	"reflect"
	"strings"
	"testing"
)

func TestAppEndpointPath(t *testing.T) {
	got := appEndpointPath("{0.0.0.00000000}.{abc}")
	want := `\\?\SWD#MMDEVAPI#{0.0.0.00000000}.{abc}#{e6327cad-dcec-4949-ae8a-991e976a79d2}`
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if appEndpointPath("  ") != "" {
		t.Error("an empty id must give an empty path (default device)")
	}
}

func TestCleanAppDevices(t *testing.T) {
	got := cleanAppDevices(map[string]string{
		" Spotify.EXE ": " Headphones ", `C:\Apps\Game.exe`: "Speakers", "empty.exe": " ", "": "x",
	})
	want := map[string]string{"spotify.exe": "Headphones", "game.exe": "Speakers"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if got := cleanAppDevices(nil); got == nil || len(got) != 0 {
		t.Error("nil input must give an empty map")
	}
}

func TestMatchOutputDevice(t *testing.T) {
	devs := []OutputDevice{{"a", "Speakers (Realtek Audio)"}, {"b", "Headphones (USB Audio)"}, {"c", "Headphones"}}
	if d, ok := matchOutputDevice(devs, "headphones"); !ok || d.ID != "c" {
		t.Errorf("exact name first: %v %v", d, ok)
	}
	if d, ok := matchOutputDevice(devs, "USB"); !ok || d.ID != "b" {
		t.Errorf("substring: %v %v", d, ok)
	}
	if _, ok := matchOutputDevice(devs, "nothing"); ok {
		t.Error("no match must report false")
	}
	if _, ok := matchOutputDevice(devs, " "); ok {
		t.Error("empty text must not match")
	}
}

func TestAppDevicesYAML(t *testing.T) {
	ec := EditableConfig{Sliders: [][]string{{"master"}}, BaudRate: 9600,
		AudioOutput: AudioOutput{AppDevices: map[string]string{"Spotify.exe": "Headphones", "a.exe": "Speakers"}}}
	out, err := applyEditableConfig([]byte("com_port: auto\n"), ec)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "app_devices:") || !strings.Contains(s, "spotify.exe: Headphones") || strings.Index(s, "a.exe") > strings.Index(s, "spotify.exe") {
		t.Errorf("config text:\n%s", s)
	}
	// no rows: an empty map, not a missing key
	out, err = applyEditableConfig([]byte("com_port: auto\n"), EditableConfig{Sliders: [][]string{{"master"}}, BaudRate: 9600})
	if err != nil || !strings.Contains(string(out), "app_devices: {}") {
		t.Errorf("empty map: %v\n%s", err, out)
	}
}
