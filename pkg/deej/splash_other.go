//go:build !windows

package deej

import "time"

// the start screen is windows-only for now
type splashScreen struct{}

func newSplash(delay time.Duration, theme string) *splashScreen { return nil }

// Close does nothing here
func (s *splashScreen) Close() {}
