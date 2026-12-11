//go:build !windows

package deej

import "errors"

// switching the sound output is Windows only
const outputsSupported = false

func listOutputs() ([]OutputDevice, string, error) {
	return []OutputDevice{}, "", errors.New("not supported on this system")
}

func setDefaultOutput(id string) error {
	return errors.New("not supported on this system")
}
