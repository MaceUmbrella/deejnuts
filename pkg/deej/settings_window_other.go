//go:build !windows

package deej

import (
	"runtime"

	"go.uber.org/zap"
)

// showSettingsWindow opens the settings page in the default browser
func showSettingsWindow(logger *zap.SugaredLogger, url string) {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	if err := startDetached(opener, url); err != nil {
		logger.Warnw("Failed to open settings in browser", "error", err)
	}
}

// toggleQuickWindow opens the quick settings page in the default browser
func toggleQuickWindow(logger *zap.SugaredLogger, url string) {
	showSettingsWindow(logger, url)
}

// toggleTrayMenu: outside windows the tray keeps its native menu
func toggleTrayMenu(logger *zap.SugaredLogger, url string) {}
