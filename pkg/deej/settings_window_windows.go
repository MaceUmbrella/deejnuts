package deej

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/lxn/win"
	"go.uber.org/zap"
	"golang.org/x/sys/windows"
)

// webWindow is a window showing one of deej's pages. each runs on its own locked OS thread
type webWindow struct {
	lock sync.Mutex
	open bool
	hwnd win.HWND
	view webview2.WebView
}

var (
	theSettingsWindow = &webWindow{}
	theQuickWindow    = &webWindow{}

	dwmapi                    = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procMonitorFromPoint      = user32.NewProc("MonitorFromPoint")
)

func webviewDataPath() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "deej", "settings-webview")
	}
	return ""
}

// systemScale is the primary screen's scale factor (1.0 at 100%)
func systemScale() float64 {
	hdc := win.GetDC(0)
	defer win.ReleaseDC(0, hdc)
	dpi := win.GetDeviceCaps(hdc, win.LOGPIXELSX)
	if dpi <= 0 {
		return 1
	}
	return float64(dpi) / 96
}

// showSettingsWindow opens the settings window, or brings it to the front if it's already open.
// without the WebView2 runtime it falls back to the default browser
func showSettingsWindow(logger *zap.SugaredLogger, url string) {
	sw := theSettingsWindow

	sw.lock.Lock()
	if sw.open {
		if sw.hwnd != 0 {
			win.ShowWindow(sw.hwnd, win.SW_RESTORE)
			win.SetForegroundWindow(sw.hwnd)
		}
		sw.lock.Unlock()
		return
	}
	sw.open = true
	sw.lock.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer sw.closed()

		scale := systemScale()
		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  webviewDataPath(),
			WindowOptions: webview2.WindowOptions{
				Title:  "deej settings",
				Width:  uint(1040 * scale),
				Height: uint(780 * scale),
				Center: true,
			},
		})

		if w == nil {
			logger.Warn("WebView2 isn't available, opening settings in the default browser instead")
			openInBrowser(logger, url)
			return
		}
		defer w.Destroy()

		w.SetSize(int(560*scale), int(480*scale), webview2.HintMin)
		sw.started(w)
		setWindowIconFromExe(sw.hwnd)

		w.Navigate(url)
		w.Run()

		logger.Debug("Settings window closed")
	}()
}

// toggleQuickWindow opens the small quick settings popup next to the tray, or closes it if open
func toggleQuickWindow(logger *zap.SugaredLogger, url string) {
	qw := theQuickWindow

	qw.lock.Lock()
	if qw.open {
		view := qw.view
		qw.lock.Unlock()
		if view != nil {
			view.Dispatch(view.Terminate)
		}
		return
	}
	qw.open = true
	qw.lock.Unlock()

	// remember where the click happened, to open next to the tray icon
	var cursor win.POINT
	win.GetCursorPos(&cursor)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer qw.closed()

		scale := systemScale()
		width, height := int32(360*scale), int32(520*scale)

		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  webviewDataPath(),
			WindowOptions: webview2.WindowOptions{
				Title:  "deej",
				Width:  uint(width),
				Height: uint(height),
			},
		})

		if w == nil {
			openInBrowser(logger, url)
			return
		}
		defer w.Destroy()

		qw.started(w)
		hwnd := qw.hwnd

		// a borderless popup that doesn't show in the taskbar, with rounded corners on windows 11
		win.SetWindowLongPtr(hwnd, win.GWL_STYLE, uintptr(win.WS_POPUP|win.WS_BORDER))
		win.SetWindowLongPtr(hwnd, win.GWL_EXSTYLE, uintptr(win.WS_EX_TOOLWINDOW|win.WS_EX_TOPMOST))
		const dwmwaWindowCornerPreference, dwmwcpRound = 33, 2
		corner := uint32(dwmwcpRound)
		procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)

		x, y := quickWindowPosition(cursor, width, height, int32(12*scale))
		win.SetWindowPos(hwnd, win.HWND_TOPMOST, x, y, width, height, win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)
		win.SetForegroundWindow(hwnd)

		w.Navigate(url)

		// close when the user clicks anywhere else, like other tray flyouts
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			time.Sleep(700 * time.Millisecond)
			for {
				select {
				case <-stop:
					return
				case <-time.After(150 * time.Millisecond):
				}
				if win.GetForegroundWindow() != hwnd {
					w.Dispatch(w.Terminate)
					return
				}
			}
		}()

		w.Run()
	}()
}

// quickWindowPosition places the popup next to the click, inside the screen's work area
// (so it sits above a bottom taskbar, below a top one, and so on)
func quickWindowPosition(cursor win.POINT, width, height, margin int32) (int32, int32) {
	// POINT is passed by value, packed into one register on amd64
	packed := uintptr(uint32(cursor.X)) | uintptr(uint32(cursor.Y))<<32
	m, _, _ := procMonitorFromPoint.Call(packed, win.MONITOR_DEFAULTTONEAREST)
	monitor := win.HMONITOR(m)

	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(monitor, &info) {
		return cursor.X - width/2, cursor.Y - height
	}
	work := info.RcWork

	x := cursor.X - width/2
	if x+width > work.Right-margin {
		x = work.Right - margin - width
	}
	if x < work.Left+margin {
		x = work.Left + margin
	}

	y := work.Bottom - margin - height
	if cursor.Y < work.Top {
		y = work.Top + margin
	}

	return x, y
}

func (ww *webWindow) started(w webview2.WebView) {
	ww.lock.Lock()
	ww.hwnd = win.HWND(uintptr(w.Window()))
	ww.view = w
	ww.lock.Unlock()
}

func (ww *webWindow) closed() {
	ww.lock.Lock()
	ww.open = false
	ww.hwnd = 0
	ww.view = nil
	ww.lock.Unlock()
}

// use the icon embedded in deej.exe for the window's title bar and taskbar button
func setWindowIconFromExe(hwnd win.HWND) {
	instance := win.GetModuleHandle(nil)

	// rsrc 0.10+ gives deej's icon group resource id 2 (the sizes follow it);
	// older rsrc versions put the group last (id 8), so try both
	var icon win.HICON
	for _, id := range []uintptr{2, 8} {
		if icon = win.LoadIcon(instance, win.MAKEINTRESOURCE(id)); icon != 0 {
			break
		}
	}
	if icon == 0 {
		return
	}

	win.SendMessage(hwnd, win.WM_SETICON, 0, uintptr(icon))
	win.SendMessage(hwnd, win.WM_SETICON, 1, uintptr(icon))
}

func openInBrowser(logger *zap.SugaredLogger, url string) {
	// rundll32 avoids cmd.exe mangling the & and ? in the url
	if err := startDetached("rundll32", "url.dll,FileProtocolHandler", url); err != nil {
		logger.Warnw("Failed to open settings in browser", "error", err)
	}
}
