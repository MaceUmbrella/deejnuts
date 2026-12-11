//go:build !windows

package deej

// global shortcuts are windows-only for now
func (d *Deej) startHotkeys() {}

// validHotkey: shortcuts are Windows only, so any text is accepted here
func validHotkey(s string) bool { return true }
