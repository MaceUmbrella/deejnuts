package deej

import (
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestValidateImportedConfig(t *testing.T) {
	cases := []struct {
		name, yaml string
		ok         bool
	}{
		{"good", "slider_mapping:\n  0: master\n  1: [chrome.exe, spotify.exe]\ncom_port: COM3\nbaud_rate: 9600\n", true},
		{"good string keys", "slider_mapping:\n  \"0\": master\n", true},
		{"minimal", "slider_mapping:\n  0: master\n", true},
		{"bug report", "com_port: 5\nbaud_rate: -2\nslider_mapping: x\n", false},
		{"mapping not a map", "slider_mapping: x\n", false},
		{"empty mapping", "slider_mapping: {}\n", false},
		{"missing mapping", "com_port: COM3\n", false},
		{"negative key", "slider_mapping:\n  -1: master\n", false},
		{"key too big", "slider_mapping:\n  64: master\n", false},
		{"text key", "slider_mapping:\n  a: master\n", false},
		{"number value", "slider_mapping:\n  0: 5\n", false},
		{"number in list", "slider_mapping:\n  0: [master, 5]\n", false},
		{"int port", "slider_mapping:\n  0: master\ncom_port: 5\n", false},
		{"bad baud", "slider_mapping:\n  0: master\nbaud_rate: 12345\n", false},
		{"negative baud", "slider_mapping:\n  0: master\nbaud_rate: -2\n", false},
		{"text baud", "slider_mapping:\n  0: master\nbaud_rate: fast\n", false},
	}
	for _, c := range cases {
		var probe map[string]interface{}
		if err := yaml.Unmarshal([]byte(c.yaml), &probe); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		err := validateImportedConfig(probe)
		if (err == nil) != c.ok {
			t.Errorf("%s: got err %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestValidateGitHubURL(t *testing.T) {
	good := []string{"https://github.com/", "https://github.com/a/b/releases?x=1&y=2"}
	bad := []string{
		"https://github.com/ x --foo", "https://github.com/a\nb", "http://github.com/a",
		"https://github.com.evil.com/a", "https://user@github.com/a", "https://github.com:444/a",
		"https://evil.com/https://github.com/", "https://github.com/a\tb", "javascript:alert(1)",
		"https://github.com\\@evil.com/", "", " https://github.com/a",
	}
	for _, g := range good {
		if _, err := validateGitHubURL(g); err != nil {
			t.Errorf("%q should pass: %v", g, err)
		}
	}
	for _, b := range bad {
		if _, err := validateGitHubURL(b); err == nil {
			t.Errorf("%q should fail", b)
		}
	}
}

func TestValidateEditableConfig(t *testing.T) {
	mk := func(f func(ec *EditableConfig)) EditableConfig {
		ec := defaultEditableConfig()
		f(&ec)
		return ec
	}
	cases := []struct {
		name string
		ec   EditableConfig
		ok   bool
	}{
		{"default", mk(func(*EditableConfig) {}), true},
		{"baud huge", mk(func(ec *EditableConfig) { ec.BaudRate = 999999999 }), false},
		{"baud zero", mk(func(ec *EditableConfig) { ec.BaudRate = 0 }), false},
		{"no sliders", mk(func(ec *EditableConfig) { ec.Sliders = [][]string{} }), false},
		{"too many sliders", mk(func(ec *EditableConfig) { ec.Sliders = make([][]string, 65) }), false},
		{"bad hotkey", mk(func(ec *EditableConfig) { ec.Hotkeys.Pause = "zzz+!!" }), false},
		{"hotkey off", mk(func(ec *EditableConfig) { ec.Hotkeys.Pause = "" }), true},
		{"hotkey ok", mk(func(ec *EditableConfig) { ec.Hotkeys.Pause = "ctrl+alt+p" }), true},
	}
	for _, c := range cases {
		// shortcuts exist only on Windows: elsewhere any pause text is accepted
		if c.name == "bad hotkey" && runtime.GOOS != "windows" {
			continue
		}
		ec := c.ec
		if err := validateEditableConfig(&ec); (err == nil) != c.ok {
			t.Errorf("%s: err %v, want ok=%v", c.name, err, c.ok)
		}
	}

	ec := mk(func(ec *EditableConfig) { ec.SessionRefreshInterval = 1000000000 })
	if err := validateEditableConfig(&ec); err != nil || ec.SessionRefreshInterval != 3600 {
		t.Errorf("refresh not clamped: %v %d", err, ec.SessionRefreshInterval)
	}
	ec = mk(func(ec *EditableConfig) { ec.SessionRefreshInterval = -5 })
	if validateEditableConfig(&ec); ec.SessionRefreshInterval != 0 {
		t.Errorf("negative refresh not clamped: %d", ec.SessionRefreshInterval)
	}
}

func TestMethodAllowed(t *testing.T) {
	if !methodAllowed(apiMethods["/api/ui-state"], "GET") || methodAllowed(apiMethods["/api/state"], "DELETE") {
		t.Error("method table wrong")
	}
	if len(strings.Join(apiMethods["/api/overlay-preview"], "")) == 0 {
		t.Error("overlay-preview needs a method")
	}
}
