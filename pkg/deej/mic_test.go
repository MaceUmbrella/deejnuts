package deej

import (
	"reflect"
	"testing"
)

func TestMatchMicKeys(t *testing.T) {
	keys := []string{"master", "mic", "mic:usb headset (usb audio)", "mic:microphone (realtek)", "chrome.exe", "usb headset (usb audio)"}
	cases := []struct {
		target string
		want   []string
	}{
		{"mic:USB", []string{"mic:usb headset (usb audio)"}},
		{"mic: realtek ", []string{"mic:microphone (realtek)"}},
		{"mic:micro", []string{"mic:microphone (realtek)"}},
		{"mic:audio", []string{"mic:usb headset (usb audio)"}},
		{"mic:nothing", []string{}},
		{"mic:", nil},
		{"mic", nil},
		{"chrome.exe", nil},
	}
	for _, c := range cases {
		got := matchMicKeys(c.target, keys)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("matchMicKeys(%q) = %#v, want %#v", c.target, got, c.want)
		}
	}
}

func TestAssignMicKeys(t *testing.T) {
	// input order is not id order: the key follows the endpoint id, not the enumeration order
	in := []micKeyInput{
		{ID: "{0.0.1.b}", Name: "Microphone (USB)"},
		{ID: "{0.0.1.a}", Name: " microphone (usb) "},
		{ID: "{0.0.1.c}", Name: "Line In"},
		{ID: "{0.0.1.d}", Name: "MICROPHONE (USB)"},
	}
	want := []string{"mic:microphone (usb) (2)", "mic:microphone (usb)", "mic:line in", "mic:microphone (usb) (3)"}
	if got := assignMicKeys(in); !reflect.DeepEqual(got, want) {
		t.Errorf("keys = %q, want %q", got, want)
	}
	// stable: same devices, other enumeration order, same keys per id
	rev := []micKeyInput{in[3], in[2], in[1], in[0]}
	got := assignMicKeys(rev)
	if got[0] != "mic:microphone (usb) (3)" || got[2] != "mic:microphone (usb)" || got[3] != "mic:microphone (usb) (2)" {
		t.Errorf("keys changed with the order: %q", got)
	}
	// a device that is really named "... (2)" does not collide
	got = assignMicKeys([]micKeyInput{{ID: "a", Name: "x"}, {ID: "b", Name: "x"}, {ID: "c", Name: "x (2)"}})
	seen := map[string]bool{}
	for _, k := range got {
		if seen[k] {
			t.Errorf("duplicate key %q in %q", k, got)
		}
		seen[k] = true
	}
	// matching stays substring based and finds every duplicate
	keys := assignMicKeys(in)
	if m := matchMicKeys("mic:usb", keys); len(m) != 3 {
		t.Errorf("match = %q", m)
	}
}

func TestMicSessionKeyAndTarget(t *testing.T) {
	if got := micSessionKey("  USB Headset (USB Audio) "); got != "mic:usb headset (usb audio)" {
		t.Errorf("key = %q", got)
	}
	if !isMicTarget("Mic:Foo") || isMicTarget("mic") || isMicTarget("microsoft.exe") {
		t.Error("isMicTarget is wrong")
	}
	if friendlyTargetName("mic:usb headset") == "" {
		t.Error("no friendly name")
	}
}

func TestMicMuteHotkeyConfig(t *testing.T) {
	h := hotkeysFromMap(map[string]string{"mic_mute": " Ctrl+Shift+M "})
	if h.MicMute != "ctrl+shift+m" {
		t.Errorf("MicMute = %q", h.MicMute)
	}
	if h.normalized().MicMute != "ctrl+shift+m" {
		t.Error("normalized lost MicMute")
	}
	if hotkeysFromMap(map[string]string{}).MicMute != "" {
		t.Error("an old config must have the shortcut off")
	}
	if micMuteLabel(true) != "Unmute the microphone" || micMuteLabel(false) != "Mute the microphone" {
		t.Error("tray label")
	}
}
