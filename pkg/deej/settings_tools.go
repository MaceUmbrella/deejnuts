package deej

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// endpoints for v1.3: board health, virtual sliders, backup/import and updates

func (s *settingsServer) handleHealth(r *http.Request) (interface{}, error) {
	return s.deej.serial.Health(), nil
}

// handleVirtual moves a slider from the settings window (for testing without a board)
func (s *settingsServer) handleVirtual(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var req struct {
		Slider int     `json:"slider"`
		Value  float32 `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if req.Value < 0 {
		req.Value = 0
	} else if req.Value > 1 {
		req.Value = 1
	}
	s.deej.serial.InjectValue(req.Slider, req.Value)
	return map[string]bool{"ok": true}, nil
}

func (s *settingsServer) handleBackup(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	path, err := BackupConfig(downloadsDir())
	if err != nil {
		return nil, err
	}
	if err := revealInFolder(path); err != nil {
		s.logger.Debugw("Couldn't show the backup in its folder", "error", err)
	}
	return map[string]string{"path": path}, nil
}

// handleImport takes the raw bytes of a backup zip or config.yaml
func (s *settingsServer) handleImport(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		return nil, err
	}
	safety, err := ImportConfig(data)
	if err != nil {
		return nil, err
	}
	s.deej.sessions.choices.reload()
	return map[string]string{"safetyBackup": safety}, nil
}

func (s *settingsServer) handleUpdateCheck(r *http.Request) (interface{}, error) {
	if r.Method == http.MethodPost {
		return s.deej.CheckForUpdate(), nil
	}
	return s.deej.LastUpdateCheck(), nil
}

func (s *settingsServer) handleUpdateInstall(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	if err := s.deej.InstallUpdate(); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *settingsServer) handleOpenFolder(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	return map[string]bool{"ok": true}, openPath(configDir())
}
