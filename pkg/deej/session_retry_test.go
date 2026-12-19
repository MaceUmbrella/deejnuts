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

func TestStartRetryDelaysTotal(t *testing.T) {
	var total time.Duration
	for _, d := range startRetryDelays {
		total += d
	}
	if total < 50*time.Second || total > 70*time.Second {
		t.Fatalf("total %v, want about 60 s", total)
	}
}
