//go:build !windows

package deej

// listMonitors has no screens to offer: the popup is windows-only for now
func listMonitors() []monitorInfo { return nil }
