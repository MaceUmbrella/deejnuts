package deej

import "time"

// boardWatchTrigger wakes the watcher on every device change that Windows reports, and every 30
// seconds (and once at the start) in case a message was missed
func boardWatchTrigger() <-chan struct{} {
	out := make(chan struct{}, 1)
	changes := subscribeDeviceChange()
	ticker := time.NewTicker(30 * time.Second)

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
				time.Sleep(time.Second)
			case <-ticker.C:
			}
			send()
		}
	}()
	return out
}
