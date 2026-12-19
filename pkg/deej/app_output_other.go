//go:build !windows

package deej

import "errors"

// a sound output for single apps is Windows only
const appOutputSupported = false

func setAppEndpoint(pids []uint32, devicePath string) error {
	return errors.New("not supported on this system")
}

func getAppEndpoint(pid uint32) (string, error) {
	return "", errors.New("not supported on this system")
}
