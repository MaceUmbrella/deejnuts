package deej

import (
	"sync/atomic"
	"time"

	"github.com/getlantern/systray"
)

const (
	resumeDebounce = 5 * time.Second // windows sends two resume messages
	resumeSettle   = 2 * time.Second // the usb port and audio devices need a moment after wake-up
)

// watchPowerResume reconnects the board and scans the audio sessions again after the PC wakes up
func (d *Deej) watchPowerResume() {
	var lastResume atomic.Int64

	systray.SetOnResume(func() {
		now := time.Now().UnixNano()
		last := lastResume.Load()
		if last != 0 && now-last < int64(resumeDebounce) {
			return
		}
		lastResume.Store(now)

		go d.handleResume()
	})
}

// watchDeviceChange tells the reconnect loop when a USB or other device is added or removed
func (d *Deej) watchDeviceChange() {
	systray.SetOnDeviceChange(notifyDeviceChange)
}

func (d *Deej) handleResume() {
	defer d.recoverFromPanic()

	d.logger.Info("PC woke up, reconnecting")
	time.Sleep(resumeSettle)

	d.sessions.refreshSessions(true)

	// while paused or testing, only the sessions refresh: no volume changes
	if d.Paused() {
		return
	}
	d.serial.ForceReconnect()
}
