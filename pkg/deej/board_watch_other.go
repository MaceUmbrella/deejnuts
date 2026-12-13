//go:build !windows

package deej

import "time"

// boardWatchSafetyEvery is how often the watcher lists the ports. there is no device change
// signal on this OS
const boardWatchSafetyEvery = 15 * time.Second

// boardWatchTrigger wakes the watcher on a timer, and once at the start. call stop when the
// watcher no longer needs it
func boardWatchTrigger() (trigger <-chan struct{}, stop func()) {
	out := make(chan struct{}, 1)
	ticker := time.NewTicker(boardWatchSafetyEvery)
	done := make(chan struct{})

	go func() {
		defer recoverCrash()
		out <- struct{}{}
		for {
			select {
			case <-ticker.C:
				select {
				case out <- struct{}{}:
				default:
				}
			case <-done:
				return
			}
		}
	}()
	return out, func() {
		ticker.Stop()
		close(done)
	}
}
