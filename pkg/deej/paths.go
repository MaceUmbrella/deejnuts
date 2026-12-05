package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// installedMarkerFile is dropped next to deej.exe by the installer. an installed deej keeps its
// config and logs in the user's AppData folder, because Program Files isn't writable
const installedMarkerFile = "deej-installed"

const instanceFile = "instance.json"

// PrepareWorkingDirectory picks the folder deej keeps config.yaml and logs in, and moves there.
//
//   - a config.yaml in the current folder wins, as it always has
//   - an installed deej (installer marker, or running from Program Files) uses %APPDATA%\deej
//   - otherwise deej is portable and uses its own folder
func PrepareWorkingDirectory() (string, error) {
	if _, err := os.Stat(userConfigFilepath); err == nil {
		return os.Getwd()
	}

	exe, err := os.Executable()
	if err != nil {
		return os.Getwd()
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	exeDir := filepath.Dir(exe)

	dir := exeDir
	if isInstalledLocation(exeDir) {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("find AppData folder: %w", err)
		}
		dir = filepath.Join(base, "deej")
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", fmt.Errorf("create %s: %w", dir, err)
		}
	}

	if err := os.Chdir(dir); err != nil {
		return "", fmt.Errorf("change to %s: %w", dir, err)
	}

	return dir, nil
}

func isInstalledLocation(exeDir string) bool {
	if _, err := os.Stat(filepath.Join(exeDir, installedMarkerFile)); err == nil {
		return true
	}

	lower := strings.ToLower(exeDir) + string(filepath.Separator)
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if pf := os.Getenv(env); pf != "" && strings.HasPrefix(lower, strings.ToLower(pf)+string(filepath.Separator)) {
			return true
		}
	}

	return false
}

// configDir is the absolute folder config.yaml lives in
func configDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}

type instanceInfo struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func instanceFilePath() string {
	return filepath.Join(logDirectory, instanceFile)
}

// SignalRunningInstance asks an already running deej (same config folder) to open its settings
// window. it returns true if one answered, in which case this process should just exit
func SignalRunningInstance() bool {
	raw, err := os.ReadFile(instanceFilePath())
	if err != nil {
		return false
	}

	var info instanceInfo
	if err := json.Unmarshal(raw, &info); err != nil || info.Addr == "" {
		return false
	}

	req, err := http.NewRequest(http.MethodPost, "http://"+info.Addr+"/api/show", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Deej-Token", info.Token)

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()

	return resp.StatusCode == http.StatusOK
}

func (s *settingsServer) writeInstanceFile() error {
	if err := os.MkdirAll(logDirectory, 0755); err != nil {
		return err
	}

	raw, _ := json.Marshal(instanceInfo{Addr: s.listener.Addr().String(), Token: s.token, PID: os.Getpid()})
	return os.WriteFile(instanceFilePath(), raw, 0600)
}

func removeInstanceFile() {
	os.Remove(instanceFilePath())
}

// the installer's "Start deej with Windows" option leaves this file next to deej.exe
const installerAutostartMarker = "enable-autostart"

// applied once per user, so turning startup off in the settings window sticks
const autostartAppliedFile = "autostart-applied"

// applyInstallerAutostart turns on start-with-Windows the first time each user runs an
// installed deej, if they picked that option in the installer
func (d *Deej) applyInstallerAutostart() {
	exe, err := executablePath()
	if err != nil {
		return
	}

	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), installerAutostartMarker)); err != nil {
		return
	}

	applied := filepath.Join(logDirectory, autostartAppliedFile)
	if _, err := os.Stat(applied); err == nil {
		return
	}

	if err := SetAutostart(true); err != nil {
		d.logger.Warnw("Failed to turn on start with Windows", "error", err)
		return
	}

	os.MkdirAll(logDirectory, 0755)
	os.WriteFile(applied, []byte("1"), 0644)
	d.logger.Info("Turned on start with Windows, as chosen in the installer")
}

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find deej's path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}
