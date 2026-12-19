//go:build !windows

package deej

import "errors"

// microphone choice and mute are Windows only
const micSupported = false

func listInputs() ([]InputDevice, error) {
	return []InputDevice{}, errors.New("not supported on this system")
}

func micMuted() (bool, error) { return false, errors.New("not supported on this system") }

func setMicMuted(bool) error { return errors.New("not supported on this system") }
