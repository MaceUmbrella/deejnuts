package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// installedMarkerFile is dropped next to deej.exe by the installer. an installed deej keeps its
// config and logs in the user's AppData folder, because Program Files isn't writable
const installedMarkerFile = "deej-installed"

const instanceFile = "instance.json"

// PrepareWorkingDirectory picks the folder deej keeps config.yaml and logs in, and moves there.
//
//   - an installed deej (installer marker, or running from Program Files) always uses
//     %APPDATA%\deej, and carries over a config.yaml left next to the exe by an older deej. a
//     config.yaml in the current folder does not count: started from a folder that has one (a
//     shortcut's "Start in", a terminal in the source folder), it used that config instead of the user's
//   - a portable or development deej uses a config.yaml in the current folder, as it always has
//   - otherwise it uses its own folder
func PrepareWorkingDirectory() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return os.Getwd()
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	exeDir := filepath.Dir(exe)
	installed := isInstalledLocation(exeDir)

	_, statErr := os.Stat(userConfigFilepath)
	if useCurrentFolder(installed, statErr == nil) {
		return os.Getwd()
	}

	dir := exeDir
	if installed {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("find AppData folder: %w", err)
		}
		dir = filepath.Join(base, "deej")
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", fmt.Errorf("create %s: %w", dir, err)
		}
		// best effort: deej still starts (with its own config) if this fails
		_ = migrateLegacyConfig(exeDir, dir)
	}

	if err := os.Chdir(dir); err != nil {
		return "", fmt.Errorf("change to %s: %w", dir, err)
	}

	return dir, nil
}

// useCurrentFolder says if deej keeps its files in the current folder: only a deej that is not
// installed, and only when that folder has a config.yaml
func useCurrentFolder(installed, currentHasConfig bool) bool {
	return !installed && currentHasConfig
}

// legacyConfigMigratedMarker, in the AppData folder, records that the install folder's config.yaml
// was already looked at, so it's only ever carried over once
const legacyConfigMigratedMarker = "legacy-config-migrated"

// legacyMigratedFresh is true when this start copied an old config into a folder that had none (a new user: the setup guide still shows)
var legacyMigratedFresh bool

// migrateLegacyConfig copies a config.yaml left in the install folder (upstream deej and early
// fork versions kept it next to the exe) to dataDir, if it's newer than the one there.
// the config it replaces is kept as config.yaml.before-migration
func migrateLegacyConfig(exeDir, dataDir string) error {
	marker := filepath.Join(dataDir, legacyConfigMigratedMarker)
	if _, err := os.Stat(marker); err == nil {
		return nil
	}

	legacy := filepath.Join(exeDir, userConfigFilepath)
	legacyInfo, err := os.Stat(legacy)
	if err != nil {
		return nil // nothing to carry over
	}

	current := filepath.Join(dataDir, userConfigFilepath)
	currentInfo, err := os.Stat(current)
	hadCurrent := err == nil
	if hadCurrent {
		if !legacyInfo.ModTime().After(currentInfo.ModTime()) {
			return os.WriteFile(marker, []byte("kept the newer config already here\n"), 0644)
		}
		if err := copyFile(current, current+".before-migration"); err != nil {
			return err
		}
	}

	if err := copyFile(legacy, current); err != nil {
		return err
	}
	if !hadCurrent {
		legacyMigratedFresh = true
	}

	return os.WriteFile(marker, []byte("copied from "+legacy+"\n"), 0644)
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0644)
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

// holds the marker's modification time from the last time it was applied, so a new install
// (new marker) applies again but turning startup off in the settings window sticks
const autostartAppliedFile = "autostart-applied"

// applyInstallerAutostart turns on start-with-Windows once per install, if the user picked that
// option in the installer. deej writes the Run key only then and from the settings switch, never
// by itself at start: Windows Defender's ML flags an unsigned exe that rewrites its own Run value
func (d *Deej) applyInstallerAutostart() {
	exe, err := executablePath()
	if err != nil {
		return
	}

	info, err := os.Stat(filepath.Join(filepath.Dir(exe), installerAutostartMarker))
	if err != nil {
		return
	}
	mtime := info.ModTime().UnixNano()

	applied := filepath.Join(logDirectory, autostartAppliedFile)
	stored, _ := os.ReadFile(applied)
	if !markerDecision(string(stored), mtime) {
		return
	}

	if err := SetAutostart(true); err != nil {
		d.logger.Warnw("Failed to turn on start with Windows", "error", err)
		return
	}

	os.MkdirAll(logDirectory, 0755)
	os.WriteFile(applied, []byte(strconv.FormatInt(mtime, 10)), 0644)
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
