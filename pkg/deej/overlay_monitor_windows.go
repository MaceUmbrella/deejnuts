package deej

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")

// monitorInfoEx is MONITORINFOEXW: the screen rectangles and the device name
type monitorInfoEx struct {
	CbSize    uint32
	RcMonitor win.RECT
	RcWork    win.RECT
	DwFlags   uint32
	SzDevice  [32]uint16
}

const monitorInfoPrimary = 1

var (
	enumLock    sync.Mutex
	enumResult  []monitorInfo
	enumMonitor = syscall.NewCallback(func(hmon, hdc, rc, data uintptr) uintptr {
		var info monitorInfoEx
		info.CbSize = uint32(unsafe.Sizeof(info))
		if win.GetMonitorInfo(win.HMONITOR(hmon), (*win.MONITORINFO)(unsafe.Pointer(&info))) {
			r := info.RcMonitor
			enumResult = append(enumResult, monitorInfo{
				ID: windows.UTF16ToString(info.SzDevice[:]), Handle: hmon,
				Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Bottom,
				Primary: info.DwFlags&monitorInfoPrimary != 0,
			})
		}
		return 1
	})
)

// listMonitors lists the connected screens. call it only when needed (it is not cheap)
func listMonitors() []monitorInfo {
	enumLock.Lock()
	defer enumLock.Unlock()
	enumResult = nil
	procEnumDisplayMonitors.Call(0, 0, enumMonitor, 0)
	out := enumResult
	enumResult = nil
	return out
}
