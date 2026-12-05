package deej

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/jchv/go-webview2"
	"github.com/lxn/win"
	"go.uber.org/zap"
)

// settingsWindow owns the single settings window, which runs on its own locked OS thread
type settingsWindow struct {
	lock sync.Mutex
	open bool
	hwnd win.HWND
}

var theSettingsWindow = &settingsWindow{}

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

		defer func() {
			sw.lock.Lock()
			sw.open = false
			sw.hwnd = 0
			sw.lock.Unlock()
		}()

		dataPath := ""
		if dir, err := os.UserCacheDir(); err == nil {
			dataPath = filepath.Join(dir, "deej", "settings-webview")
		}

		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  dataPath,
			WindowOptions: webview2.WindowOptions{
				Title:  "deej settings",
				Width:  980,
				Height: 760,
				Center: true,
			},
		})

		if w == nil {
			logger.Warn("WebView2 isn't available, opening settings in the default browser instead")
			openInBrowser(logger, url)
			return
		}
		defer w.Destroy()

		w.SetSize(720, 560, webview2.HintMin)

		sw.lock.Lock()
		sw.hwnd = win.HWND(uintptr(w.Window()))
		sw.lock.Unlock()

		setWindowIconFromExe(sw.hwnd)

		w.Navigate(url)
		w.Run()

		logger.Debug("Settings window closed")
	}()
}

// use the icon embedded in deej.exe for the window's title bar and taskbar button
func setWindowIconFromExe(hwnd win.HWND) {
	instance := win.GetModuleHandle(nil)

	// rsrc gives deej's icon group resource id 8 (ids 2-7 are the individual icon sizes)
	icon := win.LoadIcon(instance, win.MAKEINTRESOURCE(8))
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
