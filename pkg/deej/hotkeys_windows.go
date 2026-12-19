package deej

import (
	"runtime"
	"strings"
	"time"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
	procGetAsyncKeyState   = user32.NewProc("GetAsyncKeyState")
)

const (
	modAlt      = 0x1
	modControl  = 0x2
	modShift    = 0x4
	modWin      = 0x8
	modNoRepeat = 0x4000

	hotkeyReloadMsg = win.WM_APP + 2
	hotkeyPauseID   = 1
	hotkeyOutputID  = 2
	hotkeyNextID    = 3
	hotkeyPrevID    = 4
	hotkeyMicID     = 5
	hotkeyPushID    = 6
	hotkeyAddAppID  = 7
	hotkeyModeID    = 10  // + index of the mode, up to 49
	hotkeySliderID  = 100 // + slider*4 + level
)

// parseHotkey turns "ctrl+shift+alt+p" into RegisterHotKey's modifiers and virtual key
func parseHotkey(s string) (mods uint32, vk uint32, ok bool) {
	for _, part := range strings.Split(strings.ToLower(s), "+") {
		part = strings.TrimSpace(part)
		switch part {
		case "ctrl", "control":
			mods |= modControl
		case "shift":
			mods |= modShift
		case "alt":
			mods |= modAlt
		case "win", "super":
			mods |= modWin
		default:
			if vk != 0 {
				return 0, 0, false
			}
			vk = keyCode(part)
			if vk == 0 {
				return 0, 0, false
			}
		}
	}
	return mods, vk, vk != 0 && mods != 0
}

func keyCode(key string) uint32 {
	switch {
	case len(key) == 1 && key[0] >= 'a' && key[0] <= 'z':
		return uint32(key[0] - 'a' + 'A')
	case len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		return uint32(key[0])
	case len(key) >= 2 && key[0] == 'f':
		n := 0
		for _, c := range key[1:] {
			if c < '0' || c > '9' {
				return 0
			}
			n = n*10 + int(c-'0')
		}
		if n >= 1 && n <= 24 {
			return uint32(0x70 + n - 1)
		}
	}

	switch key {
	case ";":
		return 0xBA
	case ",":
		return 0xBC
	case ".":
		return 0xBE
	case "/":
		return 0xBF
	case "space":
		return 0x20
	case "pause":
		return 0x13
	case "home":
		return 0x24
	case "end":
		return 0x23
	case "insert":
		return 0x2D
	case "delete":
		return 0x2E
	}
	return 0
}

// startHotkeys registers deej's global shortcuts on a dedicated thread and re-registers them
// whenever the config changes
func (d *Deej) startHotkeys() {
	threadID := make(chan uint32, 1)

	type sliderStep struct {
		slider int
		up     bool
	}
	steps := make(chan sliderStep, 8)
	go func() {
		defer recoverCrash()
		for s := range steps {
			d.stepSlider(s.slider, s.up)
		}
	}()

	go func() {
		defer recoverCrash()
		runtime.LockOSThread()
		tid := windows.GetCurrentThreadId()
		d.hotkeyThreadID.Store(tid)
		threadID <- tid

		registered := []int{}
		register := func() {
			for _, id := range registered {
				procUnregisterHotKey.Call(0, uintptr(id))
			}
			registered = registered[:0]

			failed := []string{}
			hk := d.config.Hotkeys
			if mods, vk, ok := parseHotkey(hk.Pause); ok {
				if r, _, _ := procRegisterHotKey.Call(0, hotkeyPauseID, uintptr(mods|modNoRepeat), uintptr(vk)); r != 0 {
					registered = append(registered, hotkeyPauseID)
				} else {
					failed = append(failed, hk.Pause)
					d.logger.Warnw("Couldn't register pause shortcut, another app may use it", "shortcut", hk.Pause)
				}
			}

			if hk.SwitchOutput != "" && outputsSupported {
				if mods, vk, ok := parseHotkey(hk.SwitchOutput); ok {
					if r, _, _ := procRegisterHotKey.Call(0, hotkeyOutputID, uintptr(mods|modNoRepeat), uintptr(vk)); r != 0 {
						registered = append(registered, hotkeyOutputID)
					} else {
						failed = append(failed, hk.SwitchOutput)
						d.logger.Warnw("Couldn't register sound output shortcut, another app may use it", "shortcut", hk.SwitchOutput)
					}
				}
			}
			if hk.MicMute != "" && micSupported {
				if mods, vk, ok := parseHotkey(hk.MicMute); ok {
					if r, _, _ := procRegisterHotKey.Call(0, hotkeyMicID, uintptr(mods|modNoRepeat), uintptr(vk)); r != 0 {
						registered = append(registered, hotkeyMicID)
					} else {
						failed = append(failed, hk.MicMute)
						d.logger.Warnw("Couldn't register microphone mute shortcut, another app may use it", "shortcut", hk.MicMute)
					}
				}
			}
			for _, ex := range []struct {
				id       int
				shortcut string
				what     string
				on       bool
			}{{hotkeyPushID, hk.MicPush, "microphone push", micSupported}, {hotkeyAddAppID, hk.AddFocused, "add app to a slider", true}} {
				if !ex.on {
					continue
				}
				if mods, vk, ok := parseHotkey(ex.shortcut); ok {
					if r, _, _ := procRegisterHotKey.Call(0, uintptr(ex.id), uintptr(mods|modNoRepeat), uintptr(vk)); r != 0 {
						registered = append(registered, ex.id)
					} else {
						failed = append(failed, ex.shortcut)
						d.logger.Warnw("Couldn't register a shortcut, another app may use it", "what", ex.what, "shortcut", ex.shortcut)
					}
				}
			}
			go d.applyMicPush()
			for _, nm := range []struct {
				id       int
				shortcut string
				what     string
			}{{hotkeyNextID, hk.NextMode, "next mode"}, {hotkeyPrevID, hk.PreviousMode, "previous mode"}} {
				if mods, vk, ok := parseHotkey(nm.shortcut); ok {
					if r, _, _ := procRegisterHotKey.Call(0, uintptr(nm.id), uintptr(mods|modNoRepeat), uintptr(vk)); r != 0 {
						registered = append(registered, nm.id)
					} else {
						failed = append(failed, nm.shortcut)
						d.logger.Warnw("Couldn't register a mode shortcut, another app may use it", "what", nm.what, "shortcut", nm.shortcut)
					}
				}
			}
			for i, mode := range d.config.Modes {
				if i >= maxModes {
					break
				}
				if mods, vk, ok := parseHotkey(mode.Hotkey); ok {
					if r, _, _ := procRegisterHotKey.Call(0, uintptr(hotkeyModeID+i), uintptr(mods|modNoRepeat), uintptr(vk)); r != 0 {
						registered = append(registered, hotkeyModeID+i)
					} else {
						failed = append(failed, mode.Hotkey)
						d.logger.Warnw("Couldn't register a mode shortcut, another app may use it", "mode", mode.Name, "shortcut", mode.Hotkey)
					}
				}
			}
			// the slider keys are off while a board is connected (boardConnectionChanged posts a reload)
			if d.keyboardSlidersOn() {
				mods, _, _ := parseHotkey(hk.SliderModifiers + "+a")
				if mods == 0 {
					mods = modControl | modShift
				}
				for slider := 0; slider < d.sliderCount(); slider++ {
					for level, key := range keyboardSliderColumns[slider] {
						// the keys use the top two rows, and repeat while held so a slider glides
						if level > 1 {
							break
						}
						flags := uint32(0)
						id := hotkeySliderID + slider*4 + level
						r, _, _ := procRegisterHotKey.Call(0, uintptr(id), uintptr(mods|flags), uintptr(keyCode(key)))
						if r != 0 {
							registered = append(registered, id)
						} else {
							failed = append(failed, hk.SliderModifiers+"+"+key)
						}
					}
				}
			}

			setHotkeyFailures(failed)
			d.logger.Debugw("Registered hotkeys", "count", len(registered), "failed", failed)
		}

		register()

		var msg win.MSG
		for win.GetMessage(&msg, 0, 0, 0) > 0 {
			switch msg.Message {
			case win.WM_HOTKEY:
				id := int(msg.WParam)
				switch {
				case id == hotkeyPauseID:
					go func() {
						defer d.recoverFromPanic()
						d.togglePauseFromHotkey()
					}()
				case id == hotkeyOutputID:
					go func() {
						defer d.recoverFromPanic()
						if err := d.SwitchOutput(); err != nil {
							d.logger.Warnw("Sound output shortcut failed", "error", err)
						}
					}()
				case id == hotkeyMicID:
					go func() {
						defer d.recoverFromPanic()
						if _, err := d.ToggleMicMute(); err != nil {
							d.logger.Warnw("Microphone mute shortcut failed", "error", err)
						}
					}()
				case id == hotkeyPushID:
					_, vk, _ := parseHotkey(d.config.Hotkeys.MicPush)
					go func() {
						defer d.recoverFromPanic()
						down := func() bool {
							r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
							return r&0x8000 != 0
						}
						if err := d.micPush.Press(down, time.Sleep); err != nil {
							d.logger.Warnw("Microphone push key failed", "error", err)
						}
					}()
				case id == hotkeyAddAppID:
					go func() {
						defer d.recoverFromPanic()
						if err := d.AddForegroundApp(); err != nil {
							d.logger.Warnw("Add app shortcut failed", "error", err)
						}
					}()
				case id == hotkeyNextID || id == hotkeyPrevID:
					forward := id == hotkeyNextID
					go func() {
						defer d.recoverFromPanic()
						d.modes.Cycle(forward)
					}()
				case id >= hotkeyModeID && id < hotkeyModeID+maxModes:
					index := id - hotkeyModeID
					go func() {
						defer d.recoverFromPanic()
						d.modes.ActivateIndex(index)
					}()
				case id >= hotkeySliderID:
					if !d.keyboardSlidersOn() {
						break
					}
					slider, level := (id-hotkeySliderID)/4, (id-hotkeySliderID)%4
					// one worker applies steps in order; when it falls behind, repeats are dropped
					select {
					case steps <- sliderStep{slider, level == 0}:
					default:
					}
				}
			case hotkeyReloadMsg:
				register()
			}
		}
	}()

	tid := <-threadID
	d.trackForeground()
	reload := d.config.SubscribeToChanges()
	go func() {
		defer recoverCrash()
		for range reload {
			procPostThreadMessageW.Call(uintptr(tid), hotkeyReloadMsg, 0, 0)
		}
	}()
}

// refreshHotkeys asks the hotkey thread to register the shortcuts again
func (d *Deej) refreshHotkeys() {
	if tid := d.hotkeyThreadID.Load(); tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), hotkeyReloadMsg, 0, 0)
	}
}

// validHotkey reports whether deej can register this shortcut (used by the settings save check)
func validHotkey(s string) bool {
	_, _, ok := parseHotkey(s)
	return ok
}
