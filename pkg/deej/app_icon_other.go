//go:build !windows

package deej

// exeIconPNG: app icons come from Windows .exe files only
func exeIconPNG(path string, size int) ([]byte, bool) {
	return nil, false
}
