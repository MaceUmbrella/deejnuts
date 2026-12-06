package deej

import (
	"golang.org/x/sys/windows"
)

// launchProgram starts a program through the shell, so one that needs admin rights (like the
// uninstaller) gets its UAC prompt. a plain CreateProcess would just fail
func launchProgram(path string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(path)
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// launchProgramArgs is launchProgram with command line arguments
func launchProgramArgs(path, args string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(path)
	params, _ := windows.UTF16PtrFromString(args)
	return windows.ShellExecute(0, verb, file, params, nil, windows.SW_SHOWNORMAL)
}
