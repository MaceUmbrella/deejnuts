package deej

import (
	"math"
	"strconv"
	"strings"
	"sync"
)

// hotkeyFailures lists shortcuts Windows refused to register (usually another app has them),
// for the Keyboard page
var (
	hotkeyFailuresLock sync.Mutex
	hotkeyFailures     []string
)

func setHotkeyFailures(failed []string) {
	hotkeyFailuresLock.Lock()
	hotkeyFailures = append([]string(nil), failed...)
	hotkeyFailuresLock.Unlock()
}

// HotkeyFailures returns the shortcuts that couldn't be registered last time
func HotkeyFailures() []string {
	hotkeyFailuresLock.Lock()
	defer hotkeyFailuresLock.Unlock()
	return append([]string{}, hotkeyFailures...)
}

const configKeyHotkeys = "hotkeys"

// Hotkeys holds the keyboard shortcut settings
type Hotkeys struct {
	Pause            string `json:"pause"`            // e.g. "ctrl+shift+alt+p", empty = off
	SwitchOutput     string `json:"switchOutput"`     // shortcut that switches the sound output, empty = off
	MicMute          string `json:"micMute"`          // shortcut that mutes and unmutes the microphone, empty = off
	MicPush          string `json:"micPush"`          // push-to-talk / push-to-mute key, empty = off
	MicPushMode      string `json:"micPushMode"`      // "talk" (mic muted unless the key is held) or "mute" (mic on unless the key is held)
	AddFocused       string `json:"addFocused"`       // shortcut that adds the app in front to a slider, empty = off
	AddFocusedSlider int    `json:"addFocusedSlider"` // slider that gets the app, 0 = first slider
	NextMode         string `json:"nextMode"`         // shortcut for the next mode (Default, mode 1, ... then Default again), empty = off
	PreviousMode     string `json:"previousMode"`     // shortcut for the previous mode, empty = off
	KeyboardSliders  bool   `json:"keyboardSliders"`  // modifiers + 1/Q/A/Z (slider 1), 2/W/S/X (slider 2)... (off while a board is connected)

	// SliderModifiers are held with the keyboard slider keys, e.g. "ctrl+shift"
	SliderModifiers string `json:"sliderModifiers"`

	// SliderKeys is always "steps" (top row up, the row below down, by SliderStep percent,
	// repeating while held). an old "levels" value is read as "steps"
	SliderKeys string `json:"sliderKeys"`
	SliderStep int    `json:"sliderStep"` // percent, 1-25

	// SliderStart is what the keyboard sliders do when deej starts: "current" (start from the
	// app volume), "remember" (last positions) or "full" (apps at 100%, master is not changed)
	SliderStart string `json:"sliderStart"`
}

const (
	sliderKeysSteps  = "steps"
	sliderKeysLevels = "levels" // old value, read as steps

	micPushTalk = "talk"
	micPushMute = "mute"

	sliderStartCurrent  = "current"
	sliderStartRemember = "remember"
	sliderStartFull     = "full"

	defaultSliderModifiers = "alt+shift"
	defaultSliderStep      = 5
)

func defaultHotkeys() Hotkeys {
	return Hotkeys{
		Pause:           "ctrl+shift+alt+p",
		MicPushMode:     micPushTalk,
		SliderModifiers: defaultSliderModifiers,
		SliderKeys:      sliderKeysSteps,
		SliderStart:     sliderStartCurrent,
		SliderStep:      defaultSliderStep,
	}
}

func hotkeysFromMap(raw map[string]string) Hotkeys {
	h := defaultHotkeys()
	if v, ok := raw["pause"]; ok {
		h.Pause = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := raw["switch_output"]; ok {
		h.SwitchOutput = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := raw["mic_mute"]; ok {
		h.MicMute = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := raw["mic_push"]; ok {
		h.MicPush = strings.ToLower(strings.TrimSpace(v))
	}
	switch v := strings.ToLower(strings.TrimSpace(raw["mic_push_mode"])); v {
	case micPushTalk, micPushMute:
		h.MicPushMode = v
	}
	if v, ok := raw["add_focused"]; ok {
		h.AddFocused = strings.ToLower(strings.TrimSpace(v))
	}
	if v, err := strconv.Atoi(strings.TrimSpace(raw["add_focused_slider"])); err == nil && v >= 0 {
		h.AddFocusedSlider = v
	}
	if v, ok := raw["next_mode"]; ok {
		h.NextMode = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := raw["previous_mode"]; ok {
		h.PreviousMode = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := raw["keyboard_sliders"]; ok {
		h.KeyboardSliders = strings.EqualFold(strings.TrimSpace(v), "true")
	}
	if v, ok := normalizeModifiers(raw["slider_modifiers"]); ok {
		h.SliderModifiers = v
	}
	h.SliderKeys = sliderKeysSteps // "levels" from an old config is read as steps
	switch v := strings.ToLower(strings.TrimSpace(raw["slider_start"])); v {
	case sliderStartCurrent, sliderStartRemember, sliderStartFull:
		h.SliderStart = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(raw["slider_step"])); err == nil {
		h.SliderStep = clampInt(v, 1, 25)
	}
	return h
}

func (h Hotkeys) normalized() Hotkeys {
	return hotkeysFromMap(map[string]string{
		"pause": h.Pause, "switch_output": h.SwitchOutput, "mic_mute": h.MicMute, "mic_push": h.MicPush, "mic_push_mode": h.MicPushMode, "add_focused": h.AddFocused, "add_focused_slider": strconv.Itoa(h.AddFocusedSlider), "next_mode": h.NextMode, "previous_mode": h.PreviousMode, "keyboard_sliders": strconv.FormatBool(h.KeyboardSliders),
		"slider_modifiers": h.SliderModifiers, "slider_keys": h.SliderKeys, "slider_step": strconv.Itoa(h.SliderStep), "slider_start": h.SliderStart,
	})
}

// normalizeModifiers checks a modifiers-only combo like "Shift+Ctrl" and returns it in a fixed
// order ("ctrl+shift"). it needs at least one modifier and no other keys
func normalizeModifiers(s string) (string, bool) {
	have := map[string]bool{}
	for _, part := range strings.Split(strings.ToLower(s), "+") {
		switch part = strings.TrimSpace(part); part {
		case "ctrl", "control":
			have["ctrl"] = true
		case "alt":
			have["alt"] = true
		case "shift":
			have["shift"] = true
		case "win", "super":
			have["win"] = true
		default:
			return "", false
		}
	}

	ordered := []string{}
	for _, m := range []string{"ctrl", "alt", "shift", "win"} {
		if have[m] {
			ordered = append(ordered, m)
		}
	}
	return strings.Join(ordered, "+"), len(ordered) > 0
}

// steppedPosition moves a slider position by one step up or down, landing on whole steps
// (so 37% stepping up by 5 goes to 40%, not 42%)
func steppedPosition(current float32, stepPercent int, up bool) float32 {
	if stepPercent < 1 {
		stepPercent = 1
	}
	step := float64(stepPercent) / 100
	index := math.Round(float64(current) / step)
	// already off the step grid: the first press only snaps to the next step in that direction
	if off := float64(current) - index*step; math.Abs(off) > 0.001 {
		if up && off < 0 || !up && off > 0 {
			return float32(math.Max(0, math.Min(1, index*step)))
		}
	}
	if up {
		index++
	} else {
		index--
	}
	return float32(math.Max(0, math.Min(1, index*step)))
}

// boardConnected tells if a real board is connected (not virtual or testing values)
func (d *Deej) boardConnected() bool {
	return d != nil && d.serial != nil && d.serial.Status().Connected
}

// keyboardSlidersOn tells if the slider keys work now: the setting is on and no board is connected
func (d *Deej) keyboardSlidersOn() bool {
	return d.config.Hotkeys.KeyboardSliders && (d.config.NoBoard || !d.boardConnected())
}

// boardConnectionChanged re-registers the shortcuts when a board connects or goes away. it does
// nothing when the connected state is the same as last time (so not on every serial line)
func (d *Deej) boardConnectionChanged() {
	if d == nil || d.serial == nil {
		return
	}
	connected := d.boardConnected()
	if d.boardWasConnected.Swap(connected) != connected {
		d.refreshHotkeys()
	}
}

// stepSlider nudges a slider by the configured step, from where it is now
func (d *Deej) stepSlider(slider int, up bool) {
	d.serial.StepVolume(slider, d.config.Hotkeys.SliderStep, up)
}

// the keyboard columns for each slider. row 1 raises the slider and row 2 lowers it
var keyboardSliderColumns = [][4]string{
	{"1", "q", "a", "z"}, {"2", "w", "s", "x"}, {"3", "e", "d", "c"}, {"4", "r", "f", "v"},
	{"5", "t", "g", "b"}, {"6", "y", "h", "n"}, {"7", "u", "j", "m"}, {"8", "i", "k", ","},
	{"9", "o", "l", "."}, {"0", "p", ";", "/"},
}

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
		d.notifier.Notify("Volume control paused", "The sliders do not change the volume. Push the shortcut again to continue.")
	} else {
		d.notifier.Notify("Volume control is on", "Your sliders control the volume again.")
	}
}
