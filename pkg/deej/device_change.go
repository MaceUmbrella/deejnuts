package deej

import "time"

// defaultDeviceChangedHook is called (on its own goroutine) when the OS default audio device changes.
// only the Windows session finder reports this today
var defaultDeviceChangedHook func()

// watchDefaultDevice re-applies the sliders to the new default device when "follow_default_device" is on,
// so a freshly plugged-in headset starts at the slider's volume instead of whatever it was last set to
func (d *Deej) watchDefaultDevice() {
	defaultDeviceChangedHook = func() {
		defer recoverCrash()
		if !d.config.Automations.FollowDeviceChange || d.Paused() {
			return
		}

		// give the session finder a moment to pick up the new device
		time.Sleep(1500 * time.Millisecond)
		d.sessions.refreshSessions(true)
		d.serial.ReapplyAll()
		d.logger.Info("Default audio device changed, re-applied slider volumes")
	}
}
