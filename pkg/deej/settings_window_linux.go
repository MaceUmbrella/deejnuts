package deej

import (
	"go.uber.org/zap"
)

// showSettingsWindow opens the settings page in the default browser
func showSettingsWindow(logger *zap.SugaredLogger, url string) {
	if err := startDetached("xdg-open", url); err != nil {
		logger.Warnw("Failed to open settings in browser", "error", err)
	}
}
