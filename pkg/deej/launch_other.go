//go:build !windows

package deej

import "strings"

func launchProgram(path string) error {
	return startDetached(path)
}

func launchProgramArgs(path, args string) error {
	return startDetached(path, strings.Fields(args)...)
}
