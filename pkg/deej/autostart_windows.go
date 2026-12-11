package deej

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartRegistryKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartRegistryName = "deej"

	// task manager's startup apps page keeps its on/off state here
	autostartApprovedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// AutostartEnabled reports whether deej is set to start when the user logs in to Windows
func AutostartEnabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegistryKey, registry.QUERY_VALUE)
	if err != nil {
		return false, fmt.Errorf("open run key: %w", err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(autostartRegistryName)
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read run value: %w", err)
	}

	exe, err := executablePath()
	if err != nil {
		return value != "", nil
	}

	// an entry pointing at an older copy of deej somewhere else counts as off
	if !autostartValueMatches(value, exe) {
		return false, nil
	}

	// an entry from an older version has no --autostart flag: rewrite it
	if !strings.HasSuffix(strings.TrimSpace(value), autostartFlag) {
		_ = writeRunValue(exe)
	}

	// the user can switch the entry off in task manager
	return !autostartDisabledInTaskManager(), nil
}

// startupApprovedEnabled reports whether a StartupApproved value means "enabled".
// an even first byte (02, 06) is on, an odd one (03, 07) is off
func startupApprovedEnabled(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	return data[0]&1 == 0
}

// autostartDisabledInTaskManager reports whether the StartupApproved value exists and is off
func autostartDisabledInTaskManager() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartApprovedKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()

	data, _, err := key.GetBinaryValue(autostartRegistryName)
	if err != nil {
		return false
	}
	return !startupApprovedEnabled(data)
}

// autostartApprovedOn is the 12 byte "enabled" value that task manager writes
var autostartApprovedOn = []byte{0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

// markStartupApproved sets the task manager value to enabled, only if it exists
func markStartupApproved(enabled bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartApprovedKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()

	if !enabled {
		if err := key.DeleteValue(autostartRegistryName); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("delete startup approved value: %w", err)
		}
		return nil
	}

	if _, _, err := key.GetBinaryValue(autostartRegistryName); err != nil {
		return nil
	}
	return key.SetBinaryValue(autostartRegistryName, autostartApprovedOn)
}

// runValueExe pulls the exe path out of a Run key value
func runValueExe(value string) string {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, `"`) {
		if end := strings.Index(v[1:], `"`); end >= 0 {
			return v[1 : end+1]
		}
		return strings.Trim(v, `"`)
	}
	return strings.TrimSpace(strings.TrimSuffix(v, autostartFlag))
}

// autostartRepair decides what to do with an existing Run value: it returns the new value
// and true if the value must be rewritten. a different deej.exe that still exists is left alone
func autostartRepair(value, exe string, exists func(string) bool) (string, bool) {
	if strings.TrimSpace(value) == "" {
		return "", false
	}
	if autostartValueMatches(value, exe) {
		if strings.HasSuffix(strings.TrimSpace(value), autostartFlag) {
			return "", false
		}
		return autostartValue(exe), true
	}
	if !exists(runValueExe(value)) {
		return autostartValue(exe), true
	}
	return "", false
}

// repairAutostart fixes a stale Run value. it does not touch the task manager state
func repairAutostart() (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", err
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegistryKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return "", nil
	}
	defer key.Close()

	value, _, err := key.GetStringValue(autostartRegistryName)
	if err != nil {
		return "", nil
	}

	fixed, ok := autostartRepair(value, exe, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	if !ok {
		return "", nil
	}
	if err := key.SetStringValue(autostartRegistryName, fixed); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s -> %s", value, fixed), nil
}

// markerDecision reports whether the installer marker is new since the last time it was applied.
// stored is the applied file's text ("" if missing); the old format "1" never matches
func markerDecision(stored string, markerMtime int64) bool {
	return strings.TrimSpace(stored) != strconv.FormatInt(markerMtime, 10)
}

// autostartFlag tells deej that Windows started it, so it can stay in the tray
const autostartFlag = "--autostart"

// autostartValue is the Run key value for the given exe path
func autostartValue(exe string) string {
	return `"` + exe + `" ` + autostartFlag
}

// autostartValueMatches reports whether a Run key value starts the given exe, with or without the flag
func autostartValueMatches(value, exe string) bool {
	v := strings.TrimSpace(value)
	v = strings.TrimSpace(strings.TrimSuffix(v, autostartFlag))
	return strings.EqualFold(strings.Trim(v, `"`), exe)
}

// SetAutostart adds or removes deej from the user's Windows startup programs
func SetAutostart(enabled bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegistryKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open run key: %w", err)
	}
	defer key.Close()

	if !enabled {
		if err := key.DeleteValue(autostartRegistryName); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("delete run value: %w", err)
		}
		return markStartupApproved(false)
	}

	exe, err := executablePath()
	if err != nil {
		return err
	}

	if err := writeRunValue(exe); err != nil {
		return err
	}
	return markStartupApproved(true)
}

// writeRunValue writes the Run key value for the given exe
func writeRunValue(exe string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRegistryKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open run key: %w", err)
	}
	defer key.Close()

	// deej changes into its own folder on startup, so no working directory is needed here
	return key.SetStringValue(autostartRegistryName, autostartValue(exe))
}
