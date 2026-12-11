package deej

import (
	"sync/atomic"

	"github.com/gen2brain/beeep"
	"go.uber.org/zap"
)

// Notifier provides generic notification sending
type Notifier interface {
	Notify(title string, message string)
}

// notifyAlways sends a message that must show even when the user turned notifications off
// (for example a crash message). notifiers without the option fall back to Notify
func notifyAlways(n Notifier, title string, message string) {
	if a, ok := n.(interface{ NotifyAlways(string, string) }); ok {
		a.NotifyAlways(title, message)
		return
	}
	n.Notify(title, message)
}

// ToastNotifier provides toast notifications for Windows
type ToastNotifier struct {
	logger  *zap.SugaredLogger
	enabled atomic.Bool // the "notifications" config key
}

// NewToastNotifier creates a new ToastNotifier
func NewToastNotifier(logger *zap.SugaredLogger) (*ToastNotifier, error) {
	logger = logger.Named("notifier")
	tn := &ToastNotifier{logger: logger}
	tn.enabled.Store(true)

	logger.Debug("Created toast notifier instance")

	return tn, nil
}

// SetEnabled turns all toasts (except NotifyAlways) on or off. the config calls it on every load
func (tn *ToastNotifier) SetEnabled(on bool) {
	tn.enabled.Store(on)
}

// Notify sends a toast notification, unless the user turned notifications off
func (tn *ToastNotifier) Notify(title string, message string) {
	if !tn.enabled.Load() {
		tn.logger.Debugw("Notifications are off, toast not shown", "title", title)
		return
	}
	tn.NotifyAlways(title, message)
}

// NotifyAlways sends a toast notification (or falls back to other types of notification for older
// Windows versions) whatever the notifications setting is. use it for crash messages only
func (tn *ToastNotifier) NotifyAlways(title string, message string) {

	// the logo is unpacked to the temp folder (the exe stays portable)
	appIconPath, err := notificationIconPath()
	if err != nil {
		tn.logger.Errorw("Failed to write toast notification icon", "error", err)
	}

	tn.logger.Infow("Sending toast notification", "title", title, "message", message)

	// send the actual notification
	if err := beeep.Notify(title, message, appIconPath); err != nil {
		tn.logger.Errorw("Failed to send toast notification", "error", err)
	}
}
