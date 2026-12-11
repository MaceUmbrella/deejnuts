package deej

import (
	"reflect"
	"sync"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// setWebViewBackground sets the color WebView2 shows where the page has not painted yet (0xRRGGBB).
// go-webview2 does not expose the controller, so this reads its private field. without it the
// default is white: a popup that resizes shows a white flash in the new area before the page
// paints there. must run on the window's thread. failure is harmless (the old default stays)
func setWebViewBackground(w webview2.WebView, rgb uint32) {
	defer func() { recover() }()

	controller := webViewController(w)
	if controller == nil {
		return
	}
	c2 := controller.GetICoreWebView2Controller2()
	if c2 == nil {
		return
	}
	c2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb)})
}

// webViewController reads go-webview2's private WebView2 controller. nil when it is not there
// (yet). the caller must recover from a panic if the library layout changes
func webViewController(w webview2.WebView) *edge.ICoreWebView2Controller {
	browser := reflect.ValueOf(w).Elem().FieldByName("browser")
	if !browser.IsValid() || browser.IsNil() {
		return nil
	}
	chromium := browser.Elem() // *edge.Chromium
	ctl := reflect.NewAt(chromium.Elem().FieldByName("controller").Type(),
		unsafe.Pointer(chromium.Elem().FieldByName("controller").UnsafeAddr())).Elem()
	if ctl.IsNil() {
		return nil
	}
	return (*edge.ICoreWebView2Controller)(unsafe.Pointer(ctl.Pointer()))
}

// setWebViewVisible shows or hides the WebView2 controller. a hidden one stops painting and the
// page sees document.hidden, so its timers can pause. must run on the window's thread
func setWebViewVisible(w webview2.WebView, visible bool) {
	defer func() { recover() }()

	if controller := webViewController(w); controller != nil {
		_ = controller.PutIsVisible(visible)
	}
}

// minimizeWatch is a window that hides its web view while it is minimized
type minimizeWatch struct {
	view         webview2.WebView
	originalProc uintptr
	onClose      func() bool // returns true to swallow WM_CLOSE (the window stays open)
}

var (
	minimizeWatches   sync.Map // win.HWND -> *minimizeWatch
	minimizeProcOnce  sync.Once
	minimizeProcValue uintptr
)

// hideWebViewWhenMinimized subclasses the window to turn the web view off while the window is
// minimized (go-webview2 leaves it on, so the page keeps polling and painting). call it on the
// window's own thread, right after the window is created: WM_SIZE arrives on that thread too
func hideWebViewWhenMinimized(w webview2.WebView, hwnd win.HWND) {
	if hwnd == 0 {
		return
	}
	minimizeProcOnce.Do(func() {
		// a callback is never freed, so make just one for all windows
		minimizeProcValue = windows.NewCallback(minimizeWindowProc)
	})
	watch := &minimizeWatch{view: w}
	minimizeWatches.Store(hwnd, watch)
	watch.originalProc = win.SetWindowLongPtr(hwnd, win.GWL_WNDPROC, minimizeProcValue)
	if watch.originalProc == 0 {
		minimizeWatches.Delete(hwnd)
	}
}

func minimizeWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	value, ok := minimizeWatches.Load(win.HWND(hwnd))
	if !ok {
		return win.DefWindowProc(win.HWND(hwnd), uint32(msg), wParam, lParam)
	}
	watch := value.(*minimizeWatch)

	if msg == win.WM_CLOSE && watch.onClose != nil && watch.onClose() {
		return 0
	}

	// the original proc first (it resizes the web view), then the visibility
	result := win.CallWindowProc(watch.originalProc, win.HWND(hwnd), uint32(msg), wParam, lParam)

	switch msg {
	case win.WM_SIZE:
		const sizeRestored, sizeMinimized, sizeMaximized = 0, 1, 2
		switch wParam {
		case sizeMinimized:
			setWebViewVisible(watch.view, false)
		case sizeRestored, sizeMaximized:
			setWebViewVisible(watch.view, true)
		}
	case win.WM_NCDESTROY:
		minimizeWatches.Delete(win.HWND(hwnd))
	}
	return result
}

// interceptWindowClose lets fn decide about WM_CLOSE (the X button, Alt+F4) for a window that
// hideWebViewWhenMinimized already subclassed. fn returns true to keep the window open. it runs on
// the window's thread. DestroyWindow does not send WM_CLOSE, so closing in code is not affected
func interceptWindowClose(hwnd win.HWND, fn func() bool) {
	if value, ok := minimizeWatches.Load(hwnd); ok {
		value.(*minimizeWatch).onClose = fn
	}
}
