//go:build !windows

package util

import (
	"errors"
)

func getCurrentWindowProcessNames() ([]string, error) {
	return nil, errors.New("Not implemented")
}

// foregroundWindowID: only Windows tracks the window in front
func foregroundWindowID() uintptr {
	return 0
}
