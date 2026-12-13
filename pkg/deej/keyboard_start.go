package deej

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// keyboardPositionsFile holds the last keyboard slider positions, for slider_start: remember
var keyboardPositionsFile = filepath.Join(logDirectory, "keyboard_sliders.json")

// keyboardSaveDelay is how long after the last move the positions are written
const keyboardSaveDelay = 2 * time.Second

// startPositions returns the positions the keyboard sliders get when deej starts. "current"
// gives none (the sliders start from the app volume). "full" gives 1.0 and "remember" gives the
// saved position, for every slider below count that does not control master. a slider without a
// mapping entry still gets a value, because it can be mapped later
func startPositions(mode string, mapping map[int][]string, saved map[int]float32, count int) map[int]float32 {
	out := map[int]float32{}
	if mode != sliderStartFull && mode != sliderStartRemember {
		return out
	}

	for i := 0; i < count; i++ {
		master := false
		for _, target := range mapping[i] {
			if strings.EqualFold(strings.TrimSpace(target), masterSessionName) {
				master = true
				break
			}
		}
		if master {
			continue
		}

		if mode == sliderStartFull {
			out[i] = 1
		} else if v, ok := saved[i]; ok {
			out[i] = v
		}
	}
	return out
}

// loadKeyboardPositions reads the saved positions. a missing or bad file gives no positions
func loadKeyboardPositions(path string) map[int]float32 {
	out := map[int]float32{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}

	var file map[string]float32
	if err := json.Unmarshal(raw, &file); err != nil {
		return out
	}
	for key, v := range file {
		if idx, err := strconv.Atoi(key); err == nil && idx >= 0 && idx < 64 && v >= 0 && v <= 1 {
			out[idx] = v
		}
	}
	return out
}

// saveKeyboardPositions writes the positions as {"0":0.5,"2":1}
func saveKeyboardPositions(path string, pos map[int]float32) error {
	file := make(map[string]float32, len(pos))
	for idx, v := range pos {
		file[strconv.Itoa(idx)] = v
	}
	raw, err := json.Marshal(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0644)
}

// keyboardSaver collects the keyboard slider positions and writes them 2 seconds after the last
// change
type keyboardSaver struct {
	lock  sync.Mutex
	pos   map[int]float32
	timer *time.Timer
	path  string
	save  func(path string, pos map[int]float32) error
}

func newKeyboardSaver(path string) *keyboardSaver {
	return &keyboardSaver{pos: loadKeyboardPositions(path), path: path, save: saveKeyboardPositions}
}

// saved returns a copy of the positions
func (k *keyboardSaver) saved() map[int]float32 {
	k.lock.Lock()
	defer k.lock.Unlock()
	out := make(map[int]float32, len(k.pos))
	for i, v := range k.pos {
		out[i] = v
	}
	return out
}

// note records one move and schedules the write
func (k *keyboardSaver) note(slider int, position float32) {
	k.lock.Lock()
	defer k.lock.Unlock()
	k.pos[slider] = position
	if k.timer != nil {
		k.timer.Stop()
	}
	k.timer = time.AfterFunc(keyboardSaveDelay, func() {
		defer recoverCrash()
		k.flush()
	})
}

func (k *keyboardSaver) flush() {
	k.lock.Lock()
	snapshot := make(map[int]float32, len(k.pos))
	for i, v := range k.pos {
		snapshot[i] = v
	}
	k.lock.Unlock()
	_ = k.save(k.path, snapshot)
}

// startKeyboardPositions starts the saver and, 2 seconds after the start (like startModes), applies
// the start positions
func (d *Deej) startKeyboardPositions() {
	d.keyboardPos = newKeyboardSaver(keyboardPositionsFile)
	d.serial.onVirtualMove = func(slider int, position float32) {
		if d.Testing() {
			return
		}
		d.keyboardPos.note(slider, position)
	}

	go func() {
		defer recoverCrash()
		time.Sleep(2 * time.Second) // the sessions and the sound devices are ready by then
		d.applyKeyboardStart()
	}()
}

// applyKeyboardStart sets the keyboard sliders to their start positions (slider_start). it does
// nothing when the keyboard sliders are off, or while deej is paused. the volume goes up through
// the normal smooth ramp
func (d *Deej) applyKeyboardStart() {
	if d.keyboardPos == nil || !d.keyboardSlidersOn() || d.Paused() {
		return
	}

	mapping := map[int][]string{}
	d.config.SliderMapping.iterate(func(idx int, targets []string) {
		mapping[idx] = targets
	})

	positions := startPositions(d.config.Hotkeys.SliderStart, mapping, d.keyboardPos.saved(), d.sliderCount())
	if len(positions) == 0 {
		return
	}

	d.serial.beginSettle()
	for slider := 0; slider < 64; slider++ {
		if v, ok := positions[slider]; ok {
			d.serial.injectSmooth(slider, v)
		}
	}
}
