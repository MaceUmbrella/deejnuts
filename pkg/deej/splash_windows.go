//go:build windows

package deej

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// splashScreen is a small start screen for a slow start. it shows only if deej is not ready after
// the delay, and goes away on Close. a plain GDI window (like the volume popup) opens much faster
// than a WebView2 window. it closes with DestroyWindow on its own thread, as the other windows do
type splashScreen struct {
	lock   sync.Mutex
	closed bool
	hwnd   win.HWND
	done   chan struct{}

	dark, accent          bool
	light                 bool
	bg, text, muted, line uintptr
	logo                  *image.NRGBA
	bitmap                win.HBITMAP
	logoSize              int32
}

var (
	msimg32         = windows.NewLazySystemDLL("msimg32.dll")
	procAlphaBlend  = msimg32.NewProc("AlphaBlend")
	theSplash       *splashScreen
	splashClassOnce sync.Once
)

const splashTitle, splashSubtitle = "deej nuts", "just twist the knob or slide it in"

// newSplash starts waiting. theme is the appearance theme (system, light, dark or midnight)
func newSplash(delay time.Duration, theme string) *splashScreen {
	s := &splashScreen{done: make(chan struct{})}
	switch theme {
	case "light":
		s.light = true
	case "dark", "midnight":
	default:
		s.light = windowsUsesLightTheme()
	}
	switch {
	case s.light:
		s.bg, s.text, s.muted, s.line = rgb(0xff, 0xff, 0xff), rgb(0x1b, 0x1e, 0x27), rgb(0x6b, 0x72, 0x80), rgb(0xd9, 0xdc, 0xe3)
	case theme == "midnight":
		s.bg, s.text, s.muted, s.line = rgb(0x0b, 0x0c, 0x10), rgb(0xe8, 0xea, 0xef), rgb(0x9a, 0xa1, 0xb0), rgb(0x2a, 0x2d, 0x37)
	default:
		s.bg, s.text, s.muted, s.line = rgb(0x1e, 0x21, 0x28), rgb(0xe8, 0xea, 0xef), rgb(0x9a, 0xa1, 0xb0), rgb(0x3a, 0x3f, 0x4b)
	}

	go func() {
		select {
		case <-time.After(delay):
		case <-s.done:
			return
		}
		s.run()
	}()
	return s
}

// Close removes the splash, or stops it from showing. safe to call more than once
func (s *splashScreen) Close() {
	if s == nil {
		return
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.done)
	if s.hwnd != 0 {
		// WM_CLOSE: the window procedure destroys the window on its own thread
		win.PostMessage(s.hwnd, win.WM_CLOSE, 0, 0)
	}
}

func (s *splashScreen) run() {
	runtime.LockOSThread()

	instance := win.GetModuleHandle(nil)
	className, _ := syscall.UTF16PtrFromString("deejSplash")
	theSplash = s
	ok := true
	splashClassOnce.Do(func() {
		wc := win.WNDCLASSEX{
			CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
			LpfnWndProc:   syscall.NewCallback(splashWndProc),
			HInstance:     instance,
			HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
			LpszClassName: className,
		}
		ok = win.RegisterClassEx(&wc) != 0
	})
	if !ok {
		return
	}

	hwnd := win.CreateWindowEx(win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE, className, nil, win.WS_POPUP,
		0, 0, 100, 100, 0, 0, instance, nil)
	if hwnd == 0 {
		return
	}

	dpi := int32(win.GetDpiForWindow(hwnd))
	if dpi <= 0 {
		dpi = 96
	}
	px := func(v int32) int32 { return v * dpi / 96 }
	w, h := px(400), px(170)
	s.logoSize = px(96)
	s.bitmap = s.makeLogoBitmap(int(s.logoSize))

	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	monHandle, _, _ := procMonitorFromPoint.Call(0, win.MONITOR_DEFAULTTOPRIMARY)
	mon := win.HMONITOR(monHandle)
	x, y := int32(100), int32(100)
	if win.GetMonitorInfo(mon, &info) {
		x = info.RcWork.Left + (info.RcWork.Right-info.RcWork.Left-w)/2
		y = info.RcWork.Top + (info.RcWork.Bottom-info.RcWork.Top-h)/2
	}
	region, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(px(24)), uintptr(px(24)))
	procSetWindowRgn.Call(uintptr(hwnd), region, 0)

	s.lock.Lock()
	if s.closed {
		s.lock.Unlock()
		win.DestroyWindow(hwnd)
		return
	}
	s.hwnd = hwnd
	s.lock.Unlock()

	win.SetWindowPos(hwnd, win.HWND_TOPMOST, x, y, w, h, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)

	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
	if s.bitmap != 0 {
		win.DeleteObject(win.HGDIOBJ(s.bitmap))
	}
}

// makeLogoBitmap scales the logo (area average) into a premultiplied 32-bit bitmap for AlphaBlend
func (s *splashScreen) makeLogoBitmap(n int) win.HBITMAP {
	src, _ := logoImage().(*image.NRGBA)
	if src == nil || n <= 0 {
		return 0
	}
	hdc := win.GetDC(0)
	defer win.ReleaseDC(0, hdc)
	hdr := win.BITMAPINFOHEADER{BiSize: 40, BiWidth: int32(n), BiHeight: -int32(n), BiPlanes: 1, BiBitCount: 32, BiCompression: win.BI_RGB}
	var bits unsafe.Pointer
	bmp := win.CreateDIBSection(hdc, &hdr, win.DIB_RGB_COLORS, &bits, 0, 0)
	if bmp == 0 || bits == nil {
		return 0
	}
	dst := unsafe.Slice((*byte)(bits), n*n*4)
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	for y := 0; y < n; y++ {
		y0, y1 := y*sh/n, (y+1)*sh/n
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < n; x++ {
			x0, x1 := x*sw/n, (x+1)*sw/n
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, cnt int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					c := src.NRGBAAt(sb.Min.X+xx, sb.Min.Y+yy)
					al := int(c.A)
					r += int(c.R) * al
					g += int(c.G) * al
					b += int(c.B) * al
					a += al
					cnt++
				}
			}
			o := (y*n + x) * 4
			if a > 0 {
				// premultiplied: color averaged by alpha, then scaled by the mean alpha
				dst[o+2] = byte(r / a * (a / cnt) / 255)
				dst[o+1] = byte(g / a * (a / cnt) / 255)
				dst[o] = byte(b / a * (a / cnt) / 255)
			}
			dst[o+3] = byte(a / cnt)
		}
	}
	return bmp
}

func (s *splashScreen) paint(hwnd win.HWND) {
	var ps win.PAINTSTRUCT
	hdc := win.BeginPaint(hwnd, &ps)
	defer win.EndPaint(hwnd, &ps)

	var client win.RECT
	win.GetClientRect(hwnd, &client)
	fillRect(hdc, &client, s.bg)

	dpi := int32(win.GetDpiForWindow(hwnd))
	if dpi <= 0 {
		dpi = 96
	}
	px := func(v int32) int32 { return v * dpi / 96 }

	// logo, left and centered vertically
	if s.bitmap != 0 {
		mem := win.CreateCompatibleDC(hdc)
		old := win.SelectObject(mem, win.HGDIOBJ(s.bitmap))
		top := (client.Bottom - s.logoSize) / 2
		blend := uint32(0x00000000) | 255<<16 | 1<<24 // AC_SRC_OVER, flags 0, alpha 255, AC_SRC_ALPHA
		procAlphaBlend.Call(uintptr(hdc), uintptr(px(28)), uintptr(top), uintptr(s.logoSize), uintptr(s.logoSize),
			uintptr(mem), 0, 0, uintptr(s.logoSize), uintptr(s.logoSize), uintptr(blend))
		win.SelectObject(mem, old)
		win.DeleteDC(mem)
	}

	font := func(size, weight int32) win.HFONT {
		lf := win.LOGFONT{LfHeight: -px(size), LfWeight: weight, LfQuality: win.CLEARTYPE_QUALITY}
		face, _ := syscall.UTF16FromString("Segoe UI")
		copy(lf.LfFaceName[:], face)
		return win.CreateFontIndirect(&lf)
	}
	titleFont, subFont := font(26, win.FW_SEMIBOLD), font(13, win.FW_NORMAL)
	win.SetBkMode(hdc, win.TRANSPARENT)

	left := px(28) + s.logoSize + px(22)
	old := win.SelectObject(hdc, win.HGDIOBJ(titleFont))
	win.SetTextColor(hdc, win.COLORREF(s.text))
	mid := client.Bottom / 2
	drawText(hdc, splashTitle, &win.RECT{Left: left, Top: mid - px(34), Right: client.Right - px(20), Bottom: mid + px(4)}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	win.SelectObject(hdc, win.HGDIOBJ(subFont))
	win.SetTextColor(hdc, win.COLORREF(s.muted))
	drawText(hdc, splashSubtitle, &win.RECT{Left: left, Top: mid + px(4), Right: client.Right - px(20), Bottom: mid + px(50)}, dtLeft|dtNoPrefix|0x10) // 0x10 = DT_WORDBREAK
	win.SelectObject(hdc, old)
	win.DeleteObject(win.HGDIOBJ(titleFont))
	win.DeleteObject(win.HGDIOBJ(subFont))
}

func splashWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		if s := theSplash; s != nil {
			s.paint(hwnd)
			return 0
		}
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_CLOSE:
		win.DestroyWindow(hwnd)
		return 0
	case win.WM_DESTROY:
		win.PostQuitMessage(0)
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}
