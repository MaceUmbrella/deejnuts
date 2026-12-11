package deej

import (
	"os"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestApplyEditableConfigKeepsComments(t *testing.T) {
	raw, err := os.ReadFile("../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}

	out, err := applyEditableConfig(raw, EditableConfig{
		Sliders:                [][]string{{"master"}, {}, {"spotify.exe", "Discord.exe", "spotify.exe"}},
		COMPort:                "auto",
		BaudRate:               9600,
		NoiseReduction:         "high",
		AutoReconnect:          true,
		SessionRefreshInterval: 10,
	})
	if err != nil {
		t.Fatal(err)
	}

	s := string(out)
	t.Log("\n" + s)

	for _, want := range []string{
		"# process names are case-insensitive",
		"0: master",
		"- spotify.exe",
		"- Discord.exe",
		"com_port: auto",
		"noise_reduction: high",
		"session_refresh_interval: 10",
		"# keep trying to connect",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output is missing %q", want)
		}
	}
	if strings.Contains(s, "chrome.exe") || strings.Count(s, "spotify.exe") != 1 {
		t.Errorf("slider mapping wasn't replaced cleanly")
	}

	var parsed map[string]interface{}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
}

func TestApplyEditableConfigEmptyFile(t *testing.T) {
	out, err := applyEditableConfig(nil, EditableConfig{Sliders: [][]string{{"master"}}, COMPort: "COM3", BaudRate: 9600, NoiseReduction: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "com_port: COM3") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestParseSliderLine(t *testing.T) {
	v, ok := parseSliderLine("0|1023|512\r\n")
	if !ok || len(v) != 3 || v[1] != 1 {
		t.Fatalf("got %v %v", v, ok)
	}
	if _, ok := parseSliderLine("hello\r\n"); ok {
		t.Fatal("garbage accepted")
	}
	if _, ok := parseSliderLine("4558|1\r\n"); ok {
		t.Fatal("out of range accepted")
	}
}

// run with DEEJ_TEST_PORT set to a port that's sending slider data
func TestProbePortLive(t *testing.T) {
	port := os.Getenv("DEEJ_TEST_PORT")
	if port == "" {
		t.Skip("DEEJ_TEST_PORT not set")
	}
	r := ProbePort(port, 9600, portProbeDuration)
	if !r.IsDeej || r.NumSliders != 5 {
		t.Fatalf("unexpected probe result: %+v", r)
	}
	silent := ProbePort(os.Getenv("DEEJ_TEST_SILENT_PORT"), 9600, 500*time.Millisecond)
	if silent.IsDeej || silent.Error != "" {
		t.Fatalf("silent port: %+v", silent)
	}
}

func TestFirstRunConfigIsMasterOnlyAndAuto(t *testing.T) {
	out, err := applyEditableConfig(defaultConfigTemplate, defaultEditableConfig())
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)

	for _, want := range []string{"com_port: auto", "0: master", "notifications: true", "notify_new_apps: false", "ramp_pickup: true", "follow_default_device: false", "# the port of your board"} {
		if !strings.Contains(s, want) {
			t.Errorf("first run output is missing %q", want)
		}
	}
	for _, bad := range []string{"COM4", "chrome", "spotify", "discord", "rocketleague"} {
		if strings.Contains(s, bad) {
			t.Errorf("first run output must not contain %q", bad)
		}
	}

	var parsed struct {
		SliderMapping map[int]interface{} `yaml:"slider_mapping"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.SliderMapping) != 1 {
		t.Errorf("want only slider 0, got %v", parsed.SliderMapping)
	}
}
