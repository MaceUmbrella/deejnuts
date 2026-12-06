package deej

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartRegistryKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartRegistryName = "deej"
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
		_ = SetAutostart(true)
	}
	return true, nil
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
		return nil
	}

	exe, err := executablePath()
	if err != nil {
		return err
	}

	// deej changes into its own folder on startup, so no working directory is needed here
	return key.SetStringValue(autostartRegistryName, autostartValue(exe))
}
