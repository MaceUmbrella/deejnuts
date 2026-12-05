package deej

import (
	"golang.org/x/sys/windows"
)

// ProcessPath returns the full path of the session's executable, or "" if it can't be read
// (e.g. for elevated processes when deej isn't elevated)
func (s *wcaSession) ProcessPath() string {
	return processPathByPID(s.pid)
}

func processPathByPID(pid uint32) string {
	if pid == 0 {
		return ""
	}

	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)

	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return ""
	}

	return windows.UTF16ToString(buf[:size])
}
