package deej

import (
	"strconv"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/lxn/win"
	"go.uber.org/zap"
	"golang.org/x/sys/windows"
)

// webWindow is a window showing one of deej's pages. each runs on its own locked OS thread.
//
// closing rule: a window is only ever closed with DestroyWindow on its own thread (destroyWindow).
// WM_DESTROY then ends its message loop. ending the loop another way (Terminate) leaves the window
// on screen with nobody pumping its messages: Windows reports deej as hung and kills all of it
type webWindow struct {
	lock sync.Mutex
	open bool
	hwnd win.HWND
	view webview2.WebView

	closeRequests chan struct{} // quick popup: asks its focus watcher to close it
	closedAt      time.Time     // quick popup: when it last closed
}

// destroyWindow closes the window from its own thread
func (ww *webWindow) destroyWindow() {
	ww.lock.Lock()
	view, hwnd := ww.view, ww.hwnd
	ww.lock.Unlock()
	if view != nil && hwnd != 0 {
		view.Dispatch(func() { win.DestroyWindow(hwnd) })
	}
}

var (
	settingsDirty     atomic.Bool // the page has unsaved changes (deejSetDirty)
	theSettingsWindow = &webWindow{}
	theQuickWindow    = &webWindow{}
	theMenuWindow     = &webWindow{}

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
		// a url with #page (from the quick popup's status) also switches the open window to it
		if view, page := sw.view, settingsPageFromURL(url); view != nil && page != "" {
			view.Dispatch(func() { view.Eval("window.deejShowPage && window.deejShowPage(" + strconv.Quote(page) + ")") })
		}
		sw.lock.Unlock()
		return
	}
	sw.open = true
	sw.lock.Unlock()

	go func() {
		// the thread stays locked to the end: when this goroutine returns, Go ends the thread, and
		// Windows cleans up anything still tied to it
		runtime.LockOSThread()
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

		w.SetSize(int(560*scale), int(480*scale), webview2.HintMin)
		sw.started(w)
		setWindowIconFromExe(sw.hwnd)
		hideWebViewWhenMinimized(w, sw.hwnd)

		// deejTitleBar(dark, caption, text): the page asks for a title bar in its theme colors
		// (0xRRGGBB). windows 10 only takes dark or light; windows 11 also takes the colors
		hwnd := sw.hwnd
		w.Bind("deejTitleBar", func(dark bool, caption, text float64) {
			setTitleBarColors(hwnd, dark, uint32(caption), uint32(text))
		})

		// deejSetDirty(bool): the page has changes that are not saved. the X button then asks first
		// (the page's beforeunload does not run when the window is destroyed)
		w.Bind("deejSetDirty", func(dirty bool) { settingsDirty.Store(dirty) })
		// deejCloseWindow(): the page closes the window after the user chose Save or Do not save
		w.Bind("deejCloseWindow", func() {
			settingsDirty.Store(false)
			sw.destroyWindow()
		})
		// deejCloseAck(): the page shows the close question. without it (page hung or broken), the
		// next X closes the window, so the window can always be closed
		var closeAskedAt atomic.Int64
		var closeAcked atomic.Bool
		w.Bind("deejCloseAck", func() { closeAcked.Store(true) })
		interceptWindowClose(hwnd, func() bool {
			if !settingsDirty.Load() {
				return false
			}
			if asked := closeAskedAt.Load(); asked != 0 && !closeAcked.Load() &&
				time.Since(time.Unix(0, asked)) > 1500*time.Millisecond {
				return false
			}
			closeAskedAt.Store(time.Now().UnixNano())
			closeAcked.Store(false)
			win.ShowWindow(hwnd, win.SW_RESTORE)
			win.SetForegroundWindow(hwnd)
			w.Dispatch(func() {
				w.Eval("if (window.deejConfirmClose) { window.deejCloseAck && window.deejCloseAck(); window.deejConfirmClose(); }")
			})
			return true
		})

		w.Navigate(url)
		w.Run()

		logger.Debug("Settings window closed")
		settingsDirty.Store(false)
		if onSettingsWindowClosed != nil {
			onSettingsWindowClosed()
		}
		// hand the memory of the closed window (page, JSON buffers) back to Windows
		time.AfterFunc(3*time.Second, debug.FreeOSMemory)
	}()
}

// quickFadeOut is how long the quick popup fades out before it closes (quick.js uses the same)
const quickFadeOut = 140 * time.Millisecond

// a tray click right after the popup closed is the click that took its focus away: it closes the
// popup, it doesn't open it again
const quickReopenGuard = 400 * time.Millisecond

// toggleQuickWindow opens the small quick settings popup next to the tray, or closes it if open
func toggleQuickWindow(logger *zap.SugaredLogger, url string) {
	togglePopupWindow(theQuickWindow, logger, url, 360, false)
}

// toggleTrayMenu opens deej's own tray menu (right-click), drawn in the app's theme
func toggleTrayMenu(logger *zap.SugaredLogger, url string) {
	togglePopupWindow(theMenuWindow, logger, url, 250, true)
}

// togglePopupWindow opens a borderless popup next to the tray (quick settings or the tray menu),
// or closes it if open. baseWidth is its width in px at 100% scale; the page can ask for more
// atCursor puts it next to the click (tray menu) instead of at the taskbar edge (quick popup)
func togglePopupWindow(qw *webWindow, logger *zap.SugaredLogger, url string, baseWidth float64, atCursor bool) {

	qw.lock.Lock()
	if qw.open {
		requests := qw.closeRequests
		qw.lock.Unlock()
		select {
		case requests <- struct{}{}:
		default:
		}
		return
	}
	if time.Since(qw.closedAt) < quickReopenGuard {
		qw.lock.Unlock()
		return
	}
	qw.open = true
	qw.closeRequests = make(chan struct{}, 1)
	requests := qw.closeRequests
	qw.lock.Unlock()

	// remember where the click happened, to open next to the tray icon
	var cursor win.POINT
	win.GetCursorPos(&cursor)

	go func() {
		// locked to the end, see showSettingsWindow
		runtime.LockOSThread()
		defer func() {
			qw.closed()
			qw.lock.Lock()
			qw.closedAt = time.Now()
			qw.lock.Unlock()
		}()

		scale := systemScale()
		width, height := int32(baseWidth*scale), int32(420*scale)
		margin := int32(12 * scale)

		var w webview2.WebView
		withOffscreenCreation(func() {
			w = webview2.NewWithOptions(webview2.WebViewOptions{
				AutoFocus: true,
				DataPath:  webviewDataPath(),
				WindowOptions: webview2.WindowOptions{
					Title:  "deej nuts",
					Width:  uint(width),
					Height: uint(height),
				},
			})
		})

		if w == nil {
			openInBrowser(logger, url)
			return
		}

		qw.started(w)
		hwnd := qw.hwnd

		// a borderless popup that doesn't show in the taskbar, with rounded corners on windows 11
		win.SetWindowLongPtr(hwnd, win.GWL_STYLE, uintptr(win.WS_POPUP|win.WS_BORDER))
		win.SetWindowLongPtr(hwnd, win.GWL_EXSTYLE, uintptr(win.WS_EX_TOOLWINDOW|win.WS_EX_TOPMOST))
		const dwmwaWindowCornerPreference, dwmwcpRound = 33, 2
		corner := uint32(dwmwcpRound)
		procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)

		// the page sizes the window to its content (deejFit). until it has, the window waits off
		// screen, still "visible" so the page renders and can measure itself
		place := quickWindowPlacement(cursor, margin, atCursor)
		win.SetWindowPos(hwnd, win.HWND_TOPMOST, -32000, -32000, width, height, win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW|win.SWP_NOACTIVATE)

		var shown atomic.Bool
		show := func(h int32) {
			// NOCOPYBITS: the old pixels are not copied into the new size (they are stale and flash)
			x, y := place.pos(width, h)
			win.SetWindowPos(hwnd, win.HWND_TOPMOST, x, y, width, h, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW|win.SWP_NOCOPYBITS)
			if !shown.Swap(true) {
				win.SetForegroundWindow(hwnd)
			}
		}

		// deejFit(cssHeight, devicePixelRatio, cssWidth): resize the window to the page's height, and
		// to the width the page wants (it grows with the interface size setting). called while
		// sections expand or collapse, so the window follows their animation
		w.Bind("deejFit", func(cssHeight, ratio, cssWidth float64) {
			if cssHeight <= 0 || ratio <= 0 {
				return
			}
			if cssWidth > 0 {
				if nw := int32(math.Ceil(cssWidth * ratio)); nw != width && nw >= 200 && nw <= 1200 {
					width = nw
				}
			}
			var outer, inner win.RECT
			win.GetWindowRect(hwnd, &outer)
			win.GetClientRect(hwnd, &inner)
			frame := (outer.Bottom - outer.Top) - (inner.Bottom - inner.Top)
			show(place.clampHeight(int32(math.Ceil(cssHeight*ratio)) + frame))
		})
		// deejBackground(0xRRGGBB): the page's background, shown by WebView2 wherever the page has
		// not painted yet while the window resizes (see setWebViewBackground)
		w.Bind("deejBackground", func(rgb float64) {
			w.Dispatch(func() { setWebViewBackground(w, uint32(rgb)) })
		})
		// deejClose(): Escape in the page
		w.Bind("deejClose", func() {
			select {
			case requests <- struct{}{}:
			default:
			}
		})

		w.Navigate(url)

		// a page that never reports its size still gets shown
		go func() {
			time.Sleep(1500 * time.Millisecond)
			if !shown.Load() {
				w.Dispatch(func() { show(height) })
			}
		}()

		// close when the user clicks anywhere else, like other tray flyouts. the page fades out
		// first; clicking back into the popup during the fade keeps it open
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			tick := time.NewTicker(50 * time.Millisecond)
			defer tick.Stop()

			var closeAt time.Time
			explicit := false
			startClose := func(byRequest bool) {
				explicit = explicit || byRequest
				if closeAt.IsZero() {
					closeAt = time.Now().Add(quickFadeOut)
					w.Dispatch(func() { w.Eval("window.deejClosing && window.deejClosing()") })
				}
			}

			for {
				select {
				case <-stop:
					return
				case <-requests:
					startClose(true)
				case <-tick.C:
				}

				if !shown.Load() {
					continue
				}
				focused := win.GetForegroundWindow() == hwnd
				switch {
				case !focused:
					startClose(false)
				case !closeAt.IsZero() && !explicit:
					closeAt = time.Time{}
					w.Dispatch(func() { w.Eval("window.deejOpened && window.deejOpened()") })
				}

				if !closeAt.IsZero() && time.Now().After(closeAt) {
					qw.destroyWindow()
					return
				}
			}
		}()

		w.Run()
	}()
}

// quickPlacement is where a popup goes, inside the monitor's work area. the taskbar edge is the
// difference between the monitor and its work area: the popup sits above a bottom taskbar, below a
// top one, and beside a left or right one. the tray menu (atCursor) also lines up with the click
type quickPlacement struct {
	cursor   win.POINT
	work     win.RECT
	edge     int // 0 bottom, 1 top, 2 left, 3 right
	margin   int32
	atCursor bool
}

const (
	edgeBottom = iota
	edgeTop
	edgeLeft
	edgeRight
)

func quickWindowPlacement(cursor win.POINT, margin int32, atCursor bool) quickPlacement {
	// POINT is passed by value, packed into one register on amd64
	packed := uintptr(uint32(cursor.X)) | uintptr(uint32(cursor.Y))<<32
	m, _, _ := procMonitorFromPoint.Call(packed, win.MONITOR_DEFAULTTONEAREST)

	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(win.HMONITOR(m), &info) {
		return quickPlacement{
			cursor: cursor, margin: margin, atCursor: atCursor,
			work: win.RECT{Left: cursor.X - 2000, Top: cursor.Y - 2000, Right: cursor.X + 2000, Bottom: cursor.Y + 100},
		}
	}
	p := quickPlacement{cursor: cursor, work: info.RcWork, margin: margin, atCursor: atCursor}
	mon := info.RcMonitor
	switch {
	case p.work.Top > mon.Top:
		p.edge = edgeTop
	case p.work.Left > mon.Left:
		p.edge = edgeLeft
	case p.work.Right < mon.Right:
		p.edge = edgeRight
	}
	return p
}

func clampInt32(v, lo, hi int32) int32 {
	if v > hi {
		v = hi
	}
	if v < lo {
		v = lo
	}
	return v
}

func (p quickPlacement) clampHeight(h int32) int32 {
	max := p.work.Bottom - p.work.Top - 2*p.margin
	if h > max {
		h = max
	}
	if h < 120 {
		h = 120
	}
	return h
}

// pos is the window's top-left corner for a window of w x h pixels
func (p quickPlacement) pos(w, h int32) (int32, int32) {
	lo, hi := p.work.Left+p.margin, p.work.Right-p.margin-w
	loY, hiY := p.work.Top+p.margin, p.work.Bottom-p.margin-h
	gap := p.margin / 2
	var x, y int32
	switch p.edge {
	case edgeTop:
		x, y = p.cursor.X-w/2, loY
		if p.atCursor {
			y = p.cursor.Y + gap
		}
	case edgeLeft:
		x, y = lo, p.cursor.Y-h/2
		if p.atCursor {
			x = p.cursor.X + gap
		}
	case edgeRight:
		x, y = hi, p.cursor.Y-h/2
		if p.atCursor {
			x = p.cursor.X - w - gap
		}
	default:
		x, y = p.cursor.X-w/2, hiY
		if p.atCursor {
			y = p.cursor.Y - h - gap
		}
	}
	return clampInt32(x, lo, hi), clampInt32(y, loY, hiY)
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

// setTitleBarColors makes the window's title bar follow the page theme. colors are 0xRRGGBB
func setTitleBarColors(hwnd win.HWND, dark bool, caption, text uint32) {
	const (
		dwmwaUseImmersiveDarkMode = 20
		dwmwaCaptionColor         = 35
		dwmwaTextColor            = 36
	)
	darkMode := uint32(0)
	if dark {
		darkMode = 1
	}
	procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&darkMode)), 4)

	// windows wants COLORREF (0x00BBGGRR)
	bgr := func(c uint32) uint32 { return (c&0xFF)<<16 | (c & 0xFF00) | (c>>16)&0xFF }
	capColor, txt := bgr(caption), bgr(text)
	procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaCaptionColor, uintptr(unsafe.Pointer(&capColor)), 4)
	procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaTextColor, uintptr(unsafe.Pointer(&txt)), 4)
}
