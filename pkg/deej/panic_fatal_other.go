//go:build !windows

package deej

// redirectStderr does nothing on Linux and macOS: stderr goes to the terminal or the system log
func redirectStderr(path string) error { return nil }
