//go:build !windows

package deej

// findInstalledExe: installed apps are only looked up on Windows
func findInstalledExe(name string) (string, bool) {
	return "", true
}
