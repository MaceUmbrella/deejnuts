//go:build !windows

package deej

func readSystemAccent() string { return fallbackAccent }
