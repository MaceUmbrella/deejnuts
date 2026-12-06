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
	case "quick":
		later(d.ToggleQuickSettings)
	case "settings":
		later(d.OpenSettings)
	case "rescan":
		go d.sessions.refreshSessions(true)
	case "edit-config":
		d.editConfigFile()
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
