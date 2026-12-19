package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"time"

	"github.com/omriharel/deej/pkg/deej/util"
)

// POST /api/menu {"action": ...}: what the themed tray menu (menu.html) does. the menu closes
// itself; actions that open a window wait a moment so the new window gets the focus
func (s *settingsServer) handleMenu(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("read request: %w", err)
	}

	d := s.deej
	later := func(f func()) {
		go func() {
			time.Sleep(150 * time.Millisecond)
			f()
		}()
	}

	switch body.Action {
	case "settings":
		later(d.OpenSettings)
	case "find-board":
		go d.findBoard()
	case "switch-output":
		go func() {
			defer recoverCrash()
			if err := d.SwitchOutput(); err != nil {
				d.logger.Warnw("Sound output switch failed", "error", err)
			}
		}()
	case "toggle-mic":
		go func() {
			defer recoverCrash()
			if _, err := d.ToggleMicMute(); err != nil {
				d.logger.Warnw("Microphone mute failed", "error", err)
			}
		}()
	case "add-focused":
		go func() {
			defer recoverCrash()
			if err := d.AddLastForegroundApp(); err != nil {
				d.logger.Warnw("Add the app in front failed", "error", err)
			}
		}()
	case "quit":
		later(d.signalStop)
	default:
		return nil, fmt.Errorf("unknown action %q", body.Action)
	}
	return map[string]bool{"ok": true}, nil
}

// editConfigFile opens config.yaml in a text editor
func (d *Deej) editConfigFile() {
	editor := "notepad.exe"
	switch runtime.GOOS {
	case "linux":
		editor = "xdg-open"
	case "darwin":
		editor = "open -t"
	}
	if err := util.OpenExternal(d.logger, editor, userConfigFilepath); err != nil {
		d.logger.Warnw("Failed to open config file for editing", "error", err)
	}
}

// findBoard reconnects to the board if it is not connected, and scans the audio apps again
func (d *Deej) findBoard() {
	d.sessions.refreshSessions(true)

	status := d.serial.Status()
	if status.Connected || status.Paused || status.Reconnecting {
		// the background reconnect loop is already trying, or there is nothing to do
		return
	}
	if err := d.serial.Start(); err != nil {
		d.logger.Warnw("Find my board did not connect", "error", err)
		d.serial.scheduleReconnect()
	}
}
