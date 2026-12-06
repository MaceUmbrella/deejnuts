package deej

import (
	"strings"
)

const configKeyHotkeys = "hotkeys"

// Hotkeys holds the keyboard shortcut settings
type Hotkeys struct {
	Pause           string `json:"pause"`           // e.g. "ctrl+shift+alt+p", empty = off
	KeyboardSliders bool   `json:"keyboardSliders"` // ctrl+shift + 1/Q/A/Z (slider 1), 2/W/S/X (slider 2)...
}

func defaultHotkeys() Hotkeys {
	return Hotkeys{Pause: "ctrl+shift+alt+p"}
}

func hotkeysFromMap(raw map[string]string) Hotkeys {
	h := defaultHotkeys()
	if v, ok := raw["pause"]; ok {
		h.Pause = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := raw["keyboard_sliders"]; ok {
		h.KeyboardSliders = strings.EqualFold(strings.TrimSpace(v), "true")
	}
	return h
}

// the keyboard columns for each slider. row 1 sets 100%, then 75%, 50% and 25%
var keyboardSliderColumns = [][4]string{
	{"1", "q", "a", "z"}, {"2", "w", "s", "x"}, {"3", "e", "d", "c"}, {"4", "r", "f", "v"},
	{"5", "t", "g", "b"}, {"6", "y", "h", "n"}, {"7", "u", "j", "m"}, {"8", "i", "k", ","},
	{"9", "o", "l", "."}, {"0", "p", ";", "/"},
}

var keyboardSliderLevels = [4]float32{1, 0.75, 0.5, 0.25}

// sliderCount is how many sliders deej knows about: from the board, or from the mapping
func (d *Deej) sliderCount() int {
	n := len(d.serial.Status().Values)
	d.config.SliderMapping.iterate(func(idx int, _ []string) {
		if idx+1 > n {
			n = idx + 1
		}
	})
	if n > len(keyboardSliderColumns) {
		n = len(keyboardSliderColumns)
	}
	return n
}

// togglePauseFromHotkey flips volume control and says so
func (d *Deej) togglePauseFromHotkey() {
	paused := !d.paused.Load()
	d.SetPaused(paused)

	if paused {
		d.notifier.Notify("Volume control paused", "Sliders won't change any volume until you press the shortcut again.")
	} else {
		d.notifier.Notify("Volume control is back on", "Your sliders control volume again.")
	}
}
