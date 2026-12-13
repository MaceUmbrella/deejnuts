package deej

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestNormalizeModifiers(t *testing.T) {
	cases := map[string]string{
		"ctrl+shift":       "ctrl+shift",
		"Shift + Ctrl":     "ctrl+shift",
		"alt+ctrl+shift":   "ctrl+alt+shift",
		"control+super":    "ctrl+win",
		"shift+shift":      "shift",
		"win+alt+ctrl+shf": "",
		"ctrl+a":           "",
		"":                 "",
	}
	for in, want := range cases {
		got, ok := normalizeModifiers(in)
		if want == "" {
			if ok {
				t.Errorf("normalizeModifiers(%q) = %q, want invalid", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("normalizeModifiers(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}
}

func TestSteppedPosition(t *testing.T) {
	cases := []struct {
		current float32
		step    int
		up      bool
		want    float32
	}{
		{0.50, 2, true, 0.52},
		{0.50, 2, false, 0.48},
		{0.37, 5, true, 0.40},  // off the grid: snaps up to the next step
		{0.37, 5, false, 0.35}, // and down to the one below
		{0.99, 5, true, 1},
		{0.01, 5, false, 0},
		{1, 2, true, 1},
		{0, 2, false, 0},
		{0, 1, true, 0.01},
	}
	for _, c := range cases {
		got := steppedPosition(c.current, c.step, c.up)
		if math.Abs(float64(got-c.want)) > 0.0001 {
			t.Errorf("steppedPosition(%v, %d, %v) = %v, want %v", c.current, c.step, c.up, got, c.want)
		}
	}
}

func TestHotkeysFromMap(t *testing.T) {
	h := hotkeysFromMap(map[string]string{})
	if h.SliderModifiers != "alt+shift" || h.SliderKeys != sliderKeysSteps || h.SliderStep != 5 {
		t.Fatalf("defaults = %+v", h)
	}

	h = hotkeysFromMap(map[string]string{"slider_modifiers": "Alt+Ctrl+Shift", "slider_keys": "levels", "slider_step": "40"})
	if h.SliderModifiers != "ctrl+alt+shift" || h.SliderKeys != sliderKeysSteps || h.SliderStep != 25 {
		t.Fatalf("parsed = %+v", h)
	}

	h = hotkeysFromMap(map[string]string{"slider_modifiers": "ctrl+q", "slider_keys": "jumps"})
	if h.SliderModifiers != "alt+shift" || h.SliderKeys != sliderKeysSteps {
		t.Fatalf("bad values should fall back to defaults, got %+v", h)
	}
}

// a held board slider must not reset each keyboard step: steps go on from the last keyboard volume
func TestStepVolumeRepeatsWithBoard(t *testing.T) {
	sio := &SerialIO{deej: &Deej{config: &CanonicalConfig{}}}
	sio.liveValues = []float32{0.40}
	sio.lastLineAt = time.Now()

	got := []float32{}
	events := make(chan SliderMoveEvent, 8)
	sio.sliderMoveConsumers = []chan SliderMoveEvent{events}
	for i := 0; i < 3; i++ {
		sio.StepVolume(0, 5, true)
		got = append(got, (<-events).PercentValue)
	}
	sio.StepVolume(0, 5, false)
	got = append(got, (<-events).PercentValue)

	want := []float32{0.45, 0.50, 0.55, 0.50}
	for i := range want {
		if d := got[i] - want[i]; d > 0.001 || d < -0.001 {
			t.Fatalf("steps = %v, want %v", got, want)
		}
	}

	// moving the real slider hands control back to it
	sio.stateLock.Lock()
	sio.forgetKeyboardVolume(0)
	sio.stateLock.Unlock()
	sio.StepVolume(0, 5, true)
	if v := (<-events).PercentValue; v < 0.449 || v > 0.451 {
		t.Fatalf("after a slider move, step = %v, want 0.45", v)
	}
}

func TestNextPreviousModeHotkeys(t *testing.T) {
	h := hotkeysFromMap(map[string]string{"next_mode": " Ctrl+Alt+Right ", "previous_mode": "ctrl+alt+left"})
	if h.NextMode != "ctrl+alt+right" || h.PreviousMode != "ctrl+alt+left" {
		t.Fatalf("got %q %q", h.NextMode, h.PreviousMode)
	}
	if n := h.normalized(); n.NextMode != h.NextMode || n.PreviousMode != h.PreviousMode {
		t.Fatalf("normalized lost the mode shortcuts: %+v", n)
	}
	if d := defaultHotkeys(); d.NextMode != "" || d.PreviousMode != "" {
		t.Fatal("mode shortcuts must be empty by default")
	}
}

// the slider keys are off while a board is connected, and on again when it goes away
func TestKeyboardSlidersOffWithBoard(t *testing.T) {
	d := &Deej{config: &CanonicalConfig{}}
	d.serial = &SerialIO{deej: d}
	d.config.Hotkeys.KeyboardSliders = true
	if !d.keyboardSlidersOn() {
		t.Fatal("must be on without a board")
	}
	d.serial.connected = true
	if d.keyboardSlidersOn() {
		t.Fatal("must be off with a board")
	}
	d.config.Hotkeys.KeyboardSliders = false
	d.serial.connected = false
	if d.keyboardSlidersOn() {
		t.Fatal("must be off when the setting is off")
	}
}

func TestSliderStartParse(t *testing.T) {
	for in, want := range map[string]string{"remember": "remember", "FULL": "full", "": "current", "junk": "current", "current": "current"} {
		h := hotkeysFromMap(map[string]string{"slider_start": in})
		if h.SliderStart != want {
			t.Errorf("slider_start %q = %q, want %q", in, h.SliderStart, want)
		}
		if got := h.normalized().SliderStart; got != want {
			t.Errorf("normalized slider_start %q = %q, want %q", in, got, want)
		}
	}
}

func TestSliderKeysLevelsReadAsSteps(t *testing.T) {
	if got := hotkeysFromMap(map[string]string{"slider_keys": "levels"}).normalized().SliderKeys; got != "steps" {
		t.Fatalf("levels read as %q, want steps", got)
	}
	ec := defaultEditableConfig()
	ec.Hotkeys.SliderKeys = "levels"
	out, err := applyEditableConfig(defaultConfigTemplate, ec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "slider_keys: steps") {
		t.Fatalf("writer must write slider_keys: steps")
	}
}
