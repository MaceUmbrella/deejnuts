package deej

import (
	"fmt"
	"os"
	"path/filepath"
)

func autostartDesktopFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", "deej.desktop"), nil
}

// AutostartEnabled reports whether deej is set to start on login
func AutostartEnabled() (bool, error) {
	path, err := autostartDesktopFile()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(path)
	return err == nil, nil
}

// SetAutostart adds or removes deej's XDG autostart entry
func SetAutostart(enabled bool) error {
	path, err := autostartDesktopFile()
	if err != nil {
		return err
	}

	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find deej's path: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=deej\nExec=%q --autostart\nPath=%s\nX-GNOME-Autostart-enabled=true\n", exe, filepath.Dir(exe))
	return os.WriteFile(path, []byte(entry), 0644)
}
