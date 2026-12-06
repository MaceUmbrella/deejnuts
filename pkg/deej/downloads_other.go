//go:build !windows

package deej

import (
	"path/filepath"
	"runtime"
)

func platformDownloadsDir() string { return "" }

// revealInFolder opens the file's folder in the file manager
func revealInFolder(path string) error {
	if runtime.GOOS == "darwin" {
		return startDetached("open", "-R", path)
	}
	return startDetached("xdg-open", filepath.Dir(path))
}

// openPath opens a folder in the file manager
func openPath(path string) error {
	if runtime.GOOS == "darwin" {
		return startDetached("open", path)
	}
	return startDetached("xdg-open", path)
}
