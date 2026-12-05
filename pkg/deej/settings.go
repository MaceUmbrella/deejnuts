package deej

import (
	"fmt"
	"os/exec"
)

// OpenSettings shows the settings window, starting its local server on first use
func (d *Deej) OpenSettings() {
	if d.settings == nil {
		server, err := newSettingsServer(d)
		if err != nil {
			d.logger.Warnw("Failed to start settings server", "error", err)
			d.notifier.Notify("Can't open settings", "Please check deej's logs for more details.")
			return
		}
		d.settings = server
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
