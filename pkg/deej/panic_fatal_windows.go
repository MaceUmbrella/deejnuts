package deej

import (
	"os"

	"golang.org/x/sys/windows"
)

// redirectStderr points the process stderr at a file. The Go runtime asks Windows for the stderr
// handle each time it writes a fatal error, so SetStdHandle is enough (debug.SetCrashOutput needs
// Go 1.23, CI builds with 1.22). The file stays open for the whole run
func redirectStderr(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd())); err != nil {
		f.Close()
		return err
	}
	os.Stderr = f
	return nil
}
