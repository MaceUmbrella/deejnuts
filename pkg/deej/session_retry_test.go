package deej

import (
	"errors"
	"testing"
	"time"
)

func TestRetryWithBackoff(t *testing.T) {
	delays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	fail := errors.New("no device")

	tests := []struct {
		name      string
		failFirst int // attempts that fail before one works
		wantTries int
		wantErr   bool
		wantSleep []time.Duration
	}{
		{"works first time", 0, 1, false, nil},
		{"works on retry 2", 2, 3, false, delays[:2]},
		{"never works", 99, 4, true, delays},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var slept []time.Duration
			calls, logged := 0, 0
			tries, err := retryWithBackoff(delays,
				func(d time.Duration) { slept = append(slept, d) },
				func() error {
					calls++
					if calls <= tc.failFirst {
						return fail
					}
					return nil
				},
				func(int, time.Duration, error) { logged++ })

			if tries != tc.wantTries || (err != nil) != tc.wantErr {
				t.Fatalf("tries=%d err=%v, want tries=%d err=%v", tries, err, tc.wantTries, tc.wantErr)
			}
			if len(slept) != len(tc.wantSleep) || logged != len(tc.wantSleep) {
				t.Fatalf("slept %v logged %d, want %v", slept, logged, tc.wantSleep)
			}
			for i := range slept {
				if slept[i] != tc.wantSleep[i] {
					t.Fatalf("sleep %d = %v, want %v", i, slept[i], tc.wantSleep[i])
				}
			}
		})
	}
}

func TestRetryUntilDoneStopsAtOnce(t *testing.T) {
	done := make(chan struct{})
	calls := 0
	finished := make(chan error, 1)
	go func() {
		_, err := retryUntilDone([]time.Duration{time.Minute, time.Minute}, done,
			func() error { calls++; return errors.New("no device") }, nil)
		finished <- err
	}()
	time.Sleep(50 * time.Millisecond) // it waits for the first minute now
	close(done)
	select {
	case err := <-finished:
		if !errors.Is(err, errRetryStopped) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the retry did not stop")
	}
	if calls != 1 {
		t.Fatalf("attempts = %d, want 1", calls)
	}
	// already stopped: no attempt at all
	if tries, err := retryUntilDone(startRetryDelays, done, func() error { t.Error("attempt after stop"); return nil }, nil); tries != 0 || !errors.Is(err, errRetryStopped) {
		t.Errorf("tries=%d err=%v", tries, err)
	}
	// a nil done works like the plain retry
	n := 0
	if _, err := retryUntilDone([]time.Duration{time.Millisecond}, nil, func() error {
		if n++; n < 2 {
			return errors.New("x")
		}
		return nil
	}, nil); err != nil || n != 2 {
		t.Errorf("nil done: err=%v n=%d", err, n)
	}
}

func TestStartRetryDelaysTotal(t *testing.T) {
	var total time.Duration
	for _, d := range startRetryDelays {
		total += d
	}
	if total < 50*time.Second || total > 70*time.Second {
		t.Fatalf("total %v, want about 60 s", total)
	}
}
