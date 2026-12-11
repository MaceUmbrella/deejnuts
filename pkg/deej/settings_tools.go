package deej

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

	var req struct {
		Folder string `json:"folder"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // no body = the settings folder

	dir := configDir()
	if req.Folder == "logs" {
		abs, err := filepath.Abs(logDirectory)
		if err != nil {
			return nil, err
		}
		_ = os.MkdirAll(abs, 0755)
		dir = abs
	}
	return map[string]bool{"ok": true}, openPath(dir)
}

// handleOpenURL opens a web link in the default browser (the settings window itself must not
// show other sites)
func (s *settingsServer) handleOpenURL(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if !strings.HasPrefix(req.URL, "https://github.com/") {
		return nil, fmt.Errorf("only GitHub links can be opened")
	}

	var err error
	switch runtime.GOOS {
	case "windows":
		// rundll32 avoids cmd.exe mangling the & and ? in the url
		err = startDetached("rundll32", "url.dll,FileProtocolHandler", req.URL)
	case "darwin":
		err = startDetached("open", req.URL)
	default:
		err = startDetached("xdg-open", req.URL)
	}
	return map[string]bool{"ok": err == nil}, err
}

func (s *settingsServer) handleUpdateSkip(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	if err := s.deej.SkipUpdate(); err != nil {
		return nil, err
	}
	return s.deej.LastUpdateCheck(), nil
}

// handleReset sets every setting back to its default, except the slider apps, the slider names and
// the board connection (port and speed). a backup zip goes to Downloads first
func (s *settingsServer) handleReset(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	current := s.deej.config.Editable()

	backup, err := BackupConfig(downloadsDir())
	if err != nil {
		return nil, fmt.Errorf("could not make a backup, so nothing changed: %w", err)
	}

	fresh := defaultEditableConfig()
	fresh.Sliders = current.Sliders
	fresh.SliderOptions = current.SliderOptions
	fresh.COMPort = current.COMPort
	fresh.BaudRate = current.BaudRate
	if fresh.BaudRate <= 0 {
		fresh.BaudRate = defaultBaudRate
	}

	if err := s.deej.config.Save(fresh); err != nil {
		return nil, err
	}

	s.logger.Infow("Reset settings to defaults", "backup", backup)
	return map[string]string{"backup": backup}, nil
}
