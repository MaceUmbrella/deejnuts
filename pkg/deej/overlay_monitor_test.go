package deej

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func testMonitors() []monitorInfo {
	return []monitorInfo{
		{ID: `\.\DISPLAY3`, Left: 2560, Top: 0, Right: 4480, Bottom: 1080},
		{ID: `\.\DISPLAY1`, Left: 0, Top: 0, Right: 2560, Bottom: 1440, Primary: true},
		{ID: `\.\DISPLAY2`, Left: 0, Top: 1440, Right: 1920, Bottom: 2520},
	}
}

func TestMonitorChoicesOrderAndNumbers(t *testing.T) {
	in := testMonitors()
	got := monitorChoices(in)
	want := []MonitorChoice{
		{ID: `\.\DISPLAY1`, Label: "Monitor 1", Detail: "2560 × 1440, main"},
		{ID: `\.\DISPLAY2`, Label: "Monitor 2", Detail: "1920 × 1080"},
		{ID: `\.\DISPLAY3`, Label: "Monitor 3", Detail: "1920 × 1080"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if in[0].ID != `\.\DISPLAY3` {
		t.Error("the input must not be sorted in place")
	}
	if c := monitorChoices(nil); c == nil || len(c) != 0 {
		t.Errorf("no screens must give an empty list, got %#v", c)
	}
}

func TestFindMonitor(t *testing.T) {
	ms := testMonitors()
	if m, ok := findMonitor(`\.\display2`, ms); !ok || m.ID != `\.\DISPLAY2` {
		t.Errorf("name must match without case: %+v %v", m, ok)
	}
	if _, ok := findMonitor("", ms); ok {
		t.Error("an empty name follows the active window")
	}
	if _, ok := findMonitor(`\.\DISPLAY9`, ms); ok {
		t.Error("a screen that is not connected must give false")
	}
}

func TestOverlayMonitorConfigRoundTrip(t *testing.T) {
	auto := defaultAutomations()
	if auto.OverlayMonitor != "" {
		t.Fatal("default must follow the active window")
	}
	auto.OverlayMonitor = `\.\DISPLAY2`
	out, err := applyEditableConfig([]byte("# test\n"), EditableConfig{
		Sliders: [][]string{{"master"}}, COMPort: "auto", BaudRate: 9600, Automations: auto,
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Automations map[string]string `yaml:"automations"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := automationsFromMap(parsed.Automations).OverlayMonitor; got != `\.\DISPLAY2` {
		t.Errorf("got %q\n%s", got, out)
	}
}
