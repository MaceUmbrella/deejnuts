package deej

import (
	"fmt"
	"os/exec"
)

// startSettingsServer starts the local server behind the settings window, and records it so a
// second launch of deej can ask this one to open the window instead of starting another copy
func (d *Deej) startSettingsServer() {
	server, err := newSettingsServer(d)
	if err != nil {
		d.logger.Warnw("Failed to start settings server", "error", err)
		return
	}
	d.settings = server

	if err := server.writeInstanceFile(); err != nil {
		d.logger.Warnw("Failed to write instance file", "error", err)
	}
}

// OpenSettings shows the settings window
func (d *Deej) OpenSettings() {
	if d.settings == nil {
		d.notifier.Notify("Cannot open the settings", "For more information, look in the deej nuts log file.")
		return
	}

	d.logger.Info("Opening settings window")
	showSettingsWindow(d.logger.Named("settings"), d.settings.url)
}

func startDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}
	go cmd.Wait()
	return nil
}

// OpenSettingsOnStart makes deej open the settings window as soon as it's running
func (d *Deej) OpenSettingsOnStart() {
	d.openSettingsOnStart = true
}

// SetAutostarted tells deej that Windows started it (--autostart)
func (d *Deej) SetAutostarted(v bool) {
	d.autostarted = v
}

// ShowTrayMenu opens deej's themed tray menu (windows right-click)
func (d *Deej) ShowTrayMenu() {
	if d.settings == nil {
		return
	}
	toggleTrayMenu(d.logger.Named("settings"), d.settings.pageURL("menu.html"))
}

// ToggleQuickSettings opens or closes the small quick settings popup
func (d *Deej) ToggleQuickSettings() {
	if d.settings == nil {
		return
	}
	toggleQuickWindow(d.logger.Named("settings"), d.settings.pageURL("quick.html"))
}
