//go:build !windows

package deej

import "time"

// boardWatchTrigger wakes the watcher every 5 seconds (and once at the start)
func boardWatchTrigger() <-chan struct{} {
	out := make(chan struct{}, 1)
	ticker := time.NewTicker(5 * time.Second)

	go func() {
		defer recoverCrash()
		out <- struct{}{}
		for range ticker.C {
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()
	return out
}
