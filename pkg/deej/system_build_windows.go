package deej

import "golang.org/x/sys/windows"

// windowsBuildNumber is the build of Windows (RtlGetVersion tells the truth, GetVersionEx does not)
func windowsBuildNumber() int {
	return int(windows.RtlGetVersion().BuildNumber)
}
