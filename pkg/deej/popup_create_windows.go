package deej

import (
	"syscall"
	"unsafe"
)

var (
	user32Hook                 = syscall.NewLazyDLL("user32.dll")
	procSetWindowsHookExW      = user32Hook.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx    = user32Hook.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx         = user32Hook.NewProc("CallNextHookEx")
	procGetCurrentThreadIDHook = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

// createStruct is the win32 CREATESTRUCTW (64-bit layout)
type createStruct struct {
	createParams uintptr
	instance     uintptr
	menu         uintptr
	parent       uintptr
	cy, cx       int32
	y, x         int32
	style        int32
	name         uintptr
	class        uintptr
	exStyle      uint32
}

// withOffscreenCreation runs create (go-webview2's NewWithOptions) with a thread-local CBT hook
// that moves the first top-level window it creates to -32000,-32000. go-webview2 creates that window
// at CW_USEDEFAULT and shows it (ShowWindow) before the WebView2 control exists, so the user saw a
// plain white window left of the screen center. created off screen, that window is never visible
func withOffscreenCreation(create func()) {
	const (
		whCBT         = 5
		hcbtCreateWnd = 3
		wsCaption     = 0xC00000
	)
	done := false
	cb := syscall.NewCallback(func(code int, wParam, lParam uintptr) uintptr {
		if code == hcbtCreateWnd && !done {
			// lParam: CBT_CREATEWND { lpcs *CREATESTRUCT; hwndInsertAfter }
			cs := *(**createStruct)(*(*unsafe.Pointer)(unsafe.Pointer(&lParam)))
			if cs != nil && cs.parent == 0 && uint32(cs.style)&wsCaption == wsCaption {
				cs.x, cs.y = -32000, -32000
				done = true
			}
		}
		r, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, lParam)
		return r
	})
	tid, _, _ := procGetCurrentThreadIDHook.Call()
	hook, _, _ := procSetWindowsHookExW.Call(whCBT, cb, 0, tid)
	if hook != 0 {
		defer procUnhookWindowsHookEx.Call(hook)
	}
	create()
}
