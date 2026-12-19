package deej

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"unicode"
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
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && err != io.EOF { // no body = the settings folder
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if req.Folder != "" && req.Folder != "logs" && req.Folder != backupFolderName {
		return nil, fmt.Errorf("That folder is not known. Use logs, firmware-backups, or leave it empty.")
	}

	dir := configDir()
	if req.Folder == "logs" {
		abs, err := filepath.Abs(logDirectory)
		if err != nil {
			return nil, err
		}
		_ = os.MkdirAll(abs, 0755)
		dir = abs
	}
	if req.Folder == backupFolderName {
		dir = filepath.Join(configDir(), backupFolderName)
		_ = os.MkdirAll(dir, 0755)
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
	link, err := validateGitHubURL(req.URL)
	if err != nil {
		return nil, err
	}
	req.URL = link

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

// validateGitHubURL accepts only a plain https://github.com/... link and returns it in clean form
func validateGitHubURL(raw string) (string, error) {
	bad := fmt.Errorf("Only GitHub links can be opened.")
	for _, c := range raw {
		if unicode.IsSpace(c) || unicode.IsControl(c) || c == '\\' {
			return "", bad
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.Opaque != "" {
		return "", bad
	}
	return u.String(), nil
}

// handleImportDeej takes the raw text of an original deej config.yaml and merges its sliders and board
// keys into the current settings. a backup zip goes to Downloads first
func (s *settingsServer) handleImportDeej(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("That file is too big for a deej config.")
	}

	merged, taken, err := mergeDeejConfig(s.deej.config.Editable(), raw)
	if err != nil {
		return nil, err
	}

	backup, err := BackupConfig(downloadsDir())
	if err != nil {
		return nil, fmt.Errorf("could not make a backup, so nothing changed: %w", err)
	}

	if err := s.deej.config.Save(merged); err != nil {
		return nil, err
	}

	s.logger.Infow("Imported a deej config", "keys", taken, "backup", backup)
	return map[string]interface{}{"imported": taken, "backup": backup}, nil
}
