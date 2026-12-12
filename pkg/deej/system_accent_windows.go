package deej

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procDwmGetColorizationColor = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetColorizationColor")

// readSystemAccent reads the accent color of Windows: the registry value first, then DWM, then a default
func readSystemAccent() string {
	if key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE); err == nil {
		v, _, err := key.GetIntegerValue("AccentColor")
		key.Close()
		if err == nil {
			return accentHexFromABGR(uint32(v))
		}
	}
	var color uint32 // 0xAARRGGBB
	var opaque int32
	if hr, _, _ := procDwmGetColorizationColor.Call(uintptr(unsafe.Pointer(&color)), uintptr(unsafe.Pointer(&opaque))); hr == 0 {
		return fmt.Sprintf("#%06x", color&0xffffff)
	}
	return fallbackAccent
}
