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
