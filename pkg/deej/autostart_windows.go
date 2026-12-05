package deej

import (
	"fmt"
	"os"
	"path/filepath"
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
	return strings.EqualFold(strings.Trim(value, `"`), exe), nil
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
	return key.SetStringValue(autostartRegistryName, `"`+exe+`"`)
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
