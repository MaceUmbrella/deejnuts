package deej

import "golang.org/x/sys/windows"

func platformDownloadsDir() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return ""
	}
	return dir
}

// revealInFolder opens Explorer with the file selected
func revealInFolder(path string) error {
	return startDetached("explorer.exe", "/select,", path)
}

// openPath opens a folder in Explorer
func openPath(path string) error {
	return startDetached("explorer.exe", path)
}
