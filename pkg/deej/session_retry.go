package deej

import (
	"errors"
	"time"
)

// errRetryStopped is the result of a retry that was stopped from outside
var errRetryStopped = errors.New("stopped")

// retryUntilDone is retryWithBackoff with a real wait that ends at once when done is closed.
// A nil done never stops it. When it is stopped it returns errRetryStopped and makes no more attempts
func retryUntilDone(delays []time.Duration, done <-chan struct{}, attempt func() error, onRetry func(n int, wait time.Duration, err error)) (int, error) {
	stopped := func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
	if stopped() {
		return 0, errRetryStopped
	}
	err := attempt()
	tries := 1
	for _, wait := range delays {
		if err == nil {
			break
		}
		if onRetry != nil {
			onRetry(tries, wait, err)
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-done:
			timer.Stop()
			return tries, errRetryStopped
		}
		if stopped() {
			return tries, errRetryStopped
		}
		err = attempt()
		tries++
	}
	return tries, err
}

// startRetryDelays is the wait before each retry of the first session scan. windows starts deej at login
// before the audio service has a default device, so the first scan can fail. the delays add up to ~60 s
var startRetryDelays = []time.Duration{
	500 * time.Millisecond, time.Second, 2 * time.Second, 2 * time.Second, 4 * time.Second,
	4 * time.Second, 8 * time.Second, 8 * time.Second, 15 * time.Second, 15 * time.Second,
}

// retryWithBackoff runs attempt until it works or the delays run out. onRetry is called before each wait
// (once per retry, so the log has one line per retry). sleep is a parameter so tests do not wait.
// it returns the number of attempts made and the last error (nil when it worked)
func retryWithBackoff(delays []time.Duration, sleep func(time.Duration), attempt func() error, onRetry func(n int, wait time.Duration, err error)) (int, error) {
	err := attempt()
	tries := 1
	for _, wait := range delays {
		if err == nil {
			break
		}
		if onRetry != nil {
			onRetry(tries, wait, err)
		}
		sleep(wait)
		err = attempt()
		tries++
	}
	return tries, err
}
