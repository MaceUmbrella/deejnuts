package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type quickRequest struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

// handleQuick changes one setting right away, for the quick settings popup (no Save button there)
func (s *settingsServer) handleQuick(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	var req quickRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}

	var on bool
	var text string
	json.Unmarshal(req.Value, &on)
	json.Unmarshal(req.Value, &text)

	// runtime-only switches
	switch req.Key {
	case "paused":
		s.deej.SetPaused(on)
		return map[string]bool{"ok": true}, nil
	case "testing":
		s.deej.SetTesting(on)
		return map[string]bool{"ok": true}, nil
	case "autostart":
		if err := SetAutostart(on); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, nil
	}

	ec := s.deej.config.Editable()
	a := &ec.Automations

	switch {
	case req.Key == "volumeOverlay":
		a.VolumeOverlay = on
	case req.Key == "smoothVolume":
		a.SmoothVolume = on
	case req.Key == "matchNewApps":
		a.MatchNewApps = on
	case req.Key == "notifyNewApps":
		a.NotifyNewApps = on
	case req.Key == "followDeviceChange":
		a.FollowDeviceChange = on
	case req.Key == "notifications":
		ec.Notifications = on
	case req.Key == "keyboardSliders":
		ec.Hotkeys.KeyboardSliders = on
	case req.Key == "theme":
		ec.Appearance.Theme = text
	case strings.HasPrefix(req.Key, "mode."):
		category := strings.TrimPrefix(req.Key, "mode.")
		if !isCategory(category) || (text != automationAuto && text != automationAsk && text != automationOff) {
			return nil, fmt.Errorf("bad automation mode")
		}
		modes := map[string]string{}
		for k, v := range a.Modes {
			modes[k] = v
		}
		modes[category] = text
		a.Modes = modes
	default:
		return nil, fmt.Errorf("unknown setting %q", req.Key)
	}

	if err := s.deej.config.Save(ec); err != nil {
		return nil, err
	}

	return map[string]bool{"ok": true}, nil
}

func (s *settingsServer) handleOverlayPreview(r *http.Request) (interface{}, error) {
	var req struct {
		Position string `json:"position"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	s.deej.PreviewOverlay(req.Position)
	return map[string]bool{"ok": true}, nil
}

// uninstallerPath returns the installer's uninstall.exe next to deej.exe, if deej was installed
func uninstallerPath() string {
	exe, err := executablePath()
	if err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(exe), "uninstall.exe")
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// handleUninstall starts the uninstaller (which asks for admin rights and closes deej)
func (s *settingsServer) handleUninstall(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	path := uninstallerPath()
	if path == "" {
		return nil, fmt.Errorf("this copy of deej wasn't installed with the installer. To remove it, quit deej and delete its folder")
	}

	if err := launchProgram(path); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}
