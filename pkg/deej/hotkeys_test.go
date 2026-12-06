package deej

import (
	"math"
	"testing"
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
	if h.SliderModifiers != "ctrl+shift" || h.SliderKeys != sliderKeysSteps || h.SliderStep != 2 {
		t.Fatalf("defaults = %+v", h)
	}

	h = hotkeysFromMap(map[string]string{"slider_modifiers": "Alt+Ctrl+Shift", "slider_keys": "levels", "slider_step": "40"})
	if h.SliderModifiers != "ctrl+alt+shift" || h.SliderKeys != sliderKeysLevels || h.SliderStep != 25 {
		t.Fatalf("parsed = %+v", h)
	}

	h = hotkeysFromMap(map[string]string{"slider_modifiers": "ctrl+q", "slider_keys": "jumps"})
	if h.SliderModifiers != "ctrl+shift" || h.SliderKeys != sliderKeysSteps {
		t.Fatalf("bad values should fall back to defaults, got %+v", h)
	}
}
