//go:build !windows

package util

import (
	"errors"
)

func getCurrentWindowProcessNames() ([]string, error) {
	return nil, errors.New("Not implemented")
}
