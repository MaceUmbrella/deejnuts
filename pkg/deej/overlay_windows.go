package deej

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"go.uber.org/zap"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// volumeOverlay is a small on-screen popup showing a slider's volume, like the one Windows shows
// for media keys. it never takes focus, ignores the mouse, and hides itself after a moment
type volumeOverlay struct {
	logger *zap.SugaredLogger

	once  sync.Once
	ready chan struct{}
	hwnd  win.HWND

	lock  sync.Mutex
	title string
	value float32
	style overlayStyle
}

const (
	overlayShowMsg   = win.WM_APP + 1
	overlayTimerID   = 1
	overlayHideAfter = 1400 // ms

	// logical (96 dpi) size
	overlayWidth  = 300
	overlayHeight = 76
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procFillRect                   = user32.NewProc("FillRect")
	procDrawTextW                  = user32.NewProc("DrawTextW")
	procSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procCreateSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	procCreateRoundRectRgn         = gdi32.NewProc("CreateRoundRectRgn")
)

const (
	lwaAlpha      = 0x2
	dtLeft        = 0x0
	dtRight       = 0x2
	dtVCenter     = 0x4
	dtSingleLine  = 0x20
	dtEndEllipsis = 0x8000
	dtNoPrefix    = 0x800
)

var theOverlay *volumeOverlay

func newVolumeOverlay(logger *zap.SugaredLogger) *volumeOverlay {
	return &volumeOverlay{logger: logger.Named("overlay"), ready: make(chan struct{})}
}

// Show displays (or updates) the overlay. safe to call from any goroutine
func (o *volumeOverlay) Show(title string, value float32, style overlayStyle) {
	o.once.Do(func() { go o.run() })
	<-o.ready

	if o.hwnd == 0 {
		return
	}

	o.lock.Lock()
	o.title = title
	o.value = value
	o.style = style
	o.lock.Unlock()

	win.PostMessage(o.hwnd, overlayShowMsg, 0, 0)
}

func (o *volumeOverlay) run() {
	runtime.LockOSThread()

	instance := win.GetModuleHandle(nil)
	className, _ := syscall.UTF16PtrFromString("deejVolumeOverlay")

	theOverlay = o

	wc := win.WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(overlayWndProc),
		HInstance:     instance,
		HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		LpszClassName: className,
	}

	if win.RegisterClassEx(&wc) == 0 {
		o.logger.Warn("Failed to register overlay window class")
		close(o.ready)
		return
	}

	exStyle := uint32(win.WS_EX_TOPMOST | win.WS_EX_TOOLWINDOW | win.WS_EX_NOACTIVATE | win.WS_EX_LAYERED | win.WS_EX_TRANSPARENT)
	o.hwnd = win.CreateWindowEx(exStyle, className, nil, win.WS_POPUP, 0, 0, overlayWidth, overlayHeight, 0, 0, instance, nil)
	if o.hwnd == 0 {
		o.logger.Warn("Failed to create overlay window")
		close(o.ready)
		return
	}

	procSetLayeredWindowAttributes.Call(uintptr(o.hwnd), 0, 238, lwaAlpha)
	close(o.ready)

	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

func (o *volumeOverlay) scale(v int32) int32 {
	dpi := int32(win.GetDpiForWindow(o.hwnd))
	if dpi <= 0 {
		dpi = 96
	}
	return v * dpi / 96
}

// position the overlay on the screen the user is looking at, where they chose
func (o *volumeOverlay) place() {
	o.lock.Lock()
	position := o.style.Position
	o.lock.Unlock()

	monitor := win.MonitorFromWindow(win.GetForegroundWindow(), win.MONITOR_DEFAULTTOPRIMARY)

	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(monitor, &info) {
		return
	}

	w, h := o.scale(overlayWidth), o.scale(overlayHeight)
	work := info.RcWork
	margin := o.scale(32)

	x := work.Left + (work.Right-work.Left-w)/2
	y := work.Top + (work.Bottom-work.Top-h)/2

	switch {
	case strings.HasSuffix(position, "left"):
		x = work.Left + margin
	case strings.HasSuffix(position, "right"):
		x = work.Right - w - margin
	}
	switch {
	case strings.HasPrefix(position, "top"):
		y = work.Top + margin
	case strings.HasPrefix(position, "bottom"):
		y = work.Bottom - h - o.scale(56)
	}

	win.SetWindowPos(o.hwnd, win.HWND_TOPMOST, x, y, w, h, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)

	radius := o.scale(14)
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(radius), uintptr(radius))
	procSetWindowRgn.Call(uintptr(o.hwnd), rgn, 1)
}

func rgb(r, g, b byte) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}

func fillRect(hdc win.HDC, rect *win.RECT, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(rect)), brush)
	win.DeleteObject(win.HGDIOBJ(brush))
}

func (o *volumeOverlay) font(size int32, weight int32) win.HFONT {
	lf := win.LOGFONT{LfHeight: -o.scale(size), LfWeight: weight, LfQuality: win.CLEARTYPE_QUALITY}
	face, _ := syscall.UTF16FromString("Segoe UI")
	copy(lf.LfFaceName[:], face)
	return win.CreateFontIndirect(&lf)
}

func drawText(hdc win.HDC, text string, rect *win.RECT, format uint32) {
	u, _ := syscall.UTF16FromString(text)
	procDrawTextW.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(rect)), uintptr(format))
}

func (o *volumeOverlay) paint() {
	var ps win.PAINTSTRUCT
	hdc := win.BeginPaint(o.hwnd, &ps)
	defer win.EndPaint(o.hwnd, &ps)

	o.lock.Lock()
	title, value, style := o.title, o.value, o.style
	o.lock.Unlock()

	colors := style.colors()

	var client win.RECT
	win.GetClientRect(o.hwnd, &client)

	fillRect(hdc, &client, colors.background)

	pad := o.scale(18)
	win.SetBkMode(hdc, win.TRANSPARENT)

	// title on the left, percentage on the right
	titleFont := o.font(14, win.FW_SEMIBOLD)
	old := win.SelectObject(hdc, win.HGDIOBJ(titleFont))
	win.SetTextColor(hdc, win.COLORREF(colors.text))
	titleRect := win.RECT{Left: pad, Top: o.scale(12), Right: client.Right - pad - o.scale(64), Bottom: o.scale(40)}
	drawText(hdc, title, &titleRect, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)

	pctFont := o.font(20, win.FW_BOLD)
	win.SelectObject(hdc, win.HGDIOBJ(pctFont))
	pctRect := win.RECT{Left: client.Right - pad - o.scale(80), Top: o.scale(10), Right: client.Right - pad, Bottom: o.scale(42)}
	drawText(hdc, fmt.Sprintf("%d%%", int(value*100+0.5)), &pctRect, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)

	win.SelectObject(hdc, old)
	win.DeleteObject(win.HGDIOBJ(titleFont))
	win.DeleteObject(win.HGDIOBJ(pctFont))

	// level bar
	barTop := o.scale(50)
	barHeight := o.scale(8)
	track := win.RECT{Left: pad, Top: barTop, Right: client.Right - pad, Bottom: barTop + barHeight}
	fillRect(hdc, &track, colors.track)

	fill := track
	fill.Right = track.Left + int32(float32(track.Right-track.Left)*value)
	if fill.Right > fill.Left {
		fillRect(hdc, &fill, colors.accent)
	}
}

func overlayWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	o := theOverlay

	switch msg {
	case overlayShowMsg:
		o.place()
		win.InvalidateRect(hwnd, nil, false)
		win.SetTimer(hwnd, overlayTimerID, overlayHideAfter, 0)
		return 0

	case win.WM_TIMER:
		win.KillTimer(hwnd, overlayTimerID)
		win.ShowWindow(hwnd, win.SW_HIDE)
		return 0

	case win.WM_PAINT:
		o.paint()
		return 0

	case win.WM_ERASEBKGND:
		return 1
	}

	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

type overlayColors struct {
	background, text, track, accent uintptr
}

func (s overlayStyle) colors() overlayColors {
	r, g, b := s.Accent[0], s.Accent[1], s.Accent[2]
	accent := rgb(r, g, b)

	theme := s.Theme
	if theme == "system" || theme == "" {
		theme = "dark"
		if windowsUsesLightTheme() {
			theme = "light"
		}
	}

	switch theme {
	case "light":
		return overlayColors{background: rgb(0xff, 0xff, 0xff), text: rgb(0x1b, 0x1d, 0x22), track: rgb(0xe2, 0xe5, 0xea), accent: accent}
	case "midnight":
		return overlayColors{background: rgb(0x05, 0x06, 0x0a), text: rgb(0xe8, 0xea, 0xef), track: rgb(0x1f, 0x23, 0x2c), accent: accent}
	default:
		return overlayColors{background: rgb(0x1e, 0x21, 0x28), text: rgb(0xe8, 0xea, 0xef), track: rgb(0x3a, 0x3f, 0x4b), accent: accent}
	}
}

func windowsUsesLightTheme() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	v, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 1
}
