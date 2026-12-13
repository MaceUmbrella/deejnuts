package deej

import "time"

// boardWatchSafetyEvery is the safety timer of the board watcher. a device change message from
// Windows is the main trigger, so the timer is only a net for a missed message
const boardWatchSafetyEvery = 120 * time.Second

// boardWatchTrigger wakes the watcher on every device change that Windows reports, on a slow
// safety timer, and once at the start. call stop when the watcher no longer needs it
func boardWatchTrigger() (trigger <-chan struct{}, stop func()) {
	out := make(chan struct{}, 1)
	changes := subscribeDeviceChange()
	ticker := time.NewTicker(boardWatchSafetyEvery)
	done := make(chan struct{})

	send := func() {
		select {
		case out <- struct{}{}:
		default:
		}
	}

	go func() {
		defer recoverCrash()
		send()
		for {
			select {
			case <-changes:
				// a new port needs a moment before it is listed
				select {
				case <-time.After(time.Second):
				case <-done:
					return
				}
			case <-ticker.C:
			case <-done:
				return
			}
			send()
		}
	}()
	return out, func() {
		ticker.Stop()
		unsubscribeDeviceChange(changes)
		close(done)
	}
}
