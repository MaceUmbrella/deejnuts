package deej

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"go.uber.org/zap"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// volumeOverlay is a small on-screen popup showing slider volumes, like the one Windows shows
// for media keys. it never takes focus and ignores the mouse. each slider that moves gets a row;
// a row goes away a moment after its slider stops, and the popup hides when no row is left
type volumeOverlay struct {
	logger *zap.SugaredLogger

	once  sync.Once
	ready chan struct{}
	hwnd  win.HWND

	lock  sync.Mutex
	rows  map[int]*overlayRow // by slider index
	style overlayStyle
	shown int // rows the window is sized for
}

type overlayRow struct {
	title string
	value float32
	at    time.Time

	// a pinned row is a prompt: it shows text instead of a level bar and stays until removed
	pinned bool
	text   string
}

const (
	overlayShowMsg   = win.WM_APP + 1
	overlayTimerID   = 1
	overlayTick      = 150 // ms
	overlayHideAfter = 1400 * time.Millisecond

	// logical (96 dpi) sizes
	overlayMinWidth = 300
	overlayMaxWidth = 520
	overlayPadY     = 8
	overlayRowH     = 60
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
	lwaAlpha     = 0x2
	dtLeft       = 0x0
	dtRight      = 0x2
	dtVCenter    = 0x4
	dtSingleLine = 0x20
	dtCalcRect   = 0x400
	dtNoPrefix   = 0x800
)

var theOverlay *volumeOverlay

func newVolumeOverlay(logger *zap.SugaredLogger) *volumeOverlay {
	return &volumeOverlay{logger: logger.Named("overlay"), ready: make(chan struct{}), rows: map[int]*overlayRow{}}
}

// Show displays (or updates) the row of one slider. safe to call from any goroutine
func (o *volumeOverlay) Show(idx int, title string, value float32, style overlayStyle) {
	o.once.Do(func() { go o.run() })
	<-o.ready

	if o.hwnd == 0 {
		return
	}

	o.lock.Lock()
	if existing := o.rows[idx]; existing != nil && existing.pinned {
		// a prompt for this slider stays until it is removed
		o.lock.Unlock()
		return
	}
	o.rows[idx] = &overlayRow{title: title, value: value, at: time.Now()}
	o.style = style
	o.lock.Unlock()

	win.PostMessage(o.hwnd, overlayShowMsg, 0, 0)
}

// ShowPinned shows (or updates) a prompt row for one slider. it stays until Remove is called
func (o *volumeOverlay) ShowPinned(idx int, title string, text string, style overlayStyle) {
	o.once.Do(func() { go o.run() })
	<-o.ready

	if o.hwnd == 0 {
		return
	}

	o.lock.Lock()
	o.rows[idx] = &overlayRow{title: title, at: time.Now(), pinned: true, text: text}
	o.style = style
	o.lock.Unlock()

	win.PostMessage(o.hwnd, overlayShowMsg, 0, 0)
}

// Remove takes the row of one slider away. the window hides when no row is left
func (o *volumeOverlay) Remove(idx int) {
	if o.hwnd == 0 {
		return
	}

	o.lock.Lock()
	delete(o.rows, idx)
	o.lock.Unlock()

	win.PostMessage(o.hwnd, overlayShowMsg, 0, 0)
}

func (o *volumeOverlay) run() {
	defer recoverCrash()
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
	o.hwnd = win.CreateWindowEx(exStyle, className, nil, win.WS_POPUP, 0, 0, overlayMinWidth, overlayRowH, 0, 0, instance, nil)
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

// sortedRows returns the visible rows in slider order
func (o *volumeOverlay) sortedRows() []overlayRow {
	o.lock.Lock()
	defer o.lock.Unlock()
	idx := make([]int, 0, len(o.rows))
	for i := range o.rows {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	rows := make([]overlayRow, 0, len(idx))
	for _, i := range idx {
		rows = append(rows, *o.rows[i])
	}
	return rows
}

// prune drops rows whose slider stopped a while ago and returns how many are left
func (o *volumeOverlay) prune() int {
	o.lock.Lock()
	defer o.lock.Unlock()
	for i, r := range o.rows {
		if !r.pinned && time.Since(r.at) > overlayHideAfter {
			delete(o.rows, i)
		}
	}
	return len(o.rows)
}

// width that fits the longest title on one line (titles are never cut off)
func (o *volumeOverlay) neededWidth(rows []overlayRow) int32 {
	dc := win.GetDC(o.hwnd)
	defer win.ReleaseDC(o.hwnd, dc)
	font := o.font(14, win.FW_SEMIBOLD)
	old := win.SelectObject(dc, win.HGDIOBJ(font))
	defer func() { win.SelectObject(dc, old); win.DeleteObject(win.HGDIOBJ(font)) }()

	w := o.scale(overlayMinWidth)
	for _, r := range rows {
		rect := win.RECT{Right: 4000, Bottom: 100}
		drawText(dc, r.title, &rect, dtSingleLine|dtNoPrefix|dtCalcRect)
		if need := rect.Right + o.scale(18*2+72); need > w {
			w = need
		}
		if r.pinned {
			rect = win.RECT{Right: 4000, Bottom: 100}
			drawText(dc, r.text, &rect, dtSingleLine|dtNoPrefix|dtCalcRect)
			if need := rect.Right + o.scale(18*2); need > w {
				w = need
			}
		}
	}
	if limit := o.scale(overlayMaxWidth); w > limit {
		w = limit
	}
	return w
}

// position the overlay on the screen the user is looking at, where they chose, sized for its rows
func (o *volumeOverlay) place() {
	rows := o.sortedRows()
	o.lock.Lock()
	position := o.style.Position
	o.shown = len(rows)
	o.lock.Unlock()
	if len(rows) == 0 {
		return
	}

	monitor := win.MonitorFromWindow(win.GetForegroundWindow(), win.MONITOR_DEFAULTTOPRIMARY)

	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(monitor, &info) {
		return
	}

	w, h := o.neededWidth(rows), o.scale(overlayPadY*2+overlayRowH*int32(len(rows)))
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

	rows := o.sortedRows()
	o.lock.Lock()
	style := o.style
	o.lock.Unlock()

	colors := style.colors()

	var client win.RECT
	win.GetClientRect(o.hwnd, &client)

	fillRect(hdc, &client, colors.background)

	pad := o.scale(18)
	win.SetBkMode(hdc, win.TRANSPARENT)
	titleFont := o.font(14, win.FW_SEMIBOLD)
	pctFont := o.font(20, win.FW_BOLD)
	old := win.SelectObject(hdc, win.HGDIOBJ(titleFont))
	win.SetTextColor(hdc, win.COLORREF(colors.text))

	for i, r := range rows {
		top := o.scale(overlayPadY + overlayRowH*int32(i))

		if r.pinned {
			win.SelectObject(hdc, win.HGDIOBJ(titleFont))
			titleRect := win.RECT{Left: pad, Top: top + o.scale(8), Right: client.Right - pad, Bottom: top + o.scale(32)}
			drawText(hdc, r.title, &titleRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
			textRect := win.RECT{Left: pad, Top: top + o.scale(32), Right: client.Right - pad, Bottom: top + o.scale(56)}
			drawText(hdc, r.text, &textRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
			continue
		}

		// title on the left, percentage on the right
		win.SelectObject(hdc, win.HGDIOBJ(titleFont))
		titleRect := win.RECT{Left: pad, Top: top + o.scale(8), Right: client.Right - pad - o.scale(64), Bottom: top + o.scale(36)}
		drawText(hdc, r.title, &titleRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)

		win.SelectObject(hdc, win.HGDIOBJ(pctFont))
		pctRect := win.RECT{Left: client.Right - pad - o.scale(80), Top: top + o.scale(6), Right: client.Right - pad, Bottom: top + o.scale(38)}
		drawText(hdc, fmt.Sprintf("%d%%", int(r.value*100+0.5)), &pctRect, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)

		// level bar
		barTop := top + o.scale(44)
		track := win.RECT{Left: pad, Top: barTop, Right: client.Right - pad, Bottom: barTop + o.scale(8)}
		fillRect(hdc, &track, colors.track)
		fill := track
		fill.Right = track.Left + int32(float32(track.Right-track.Left)*r.value)
		if fill.Right > fill.Left {
			fillRect(hdc, &fill, colors.accent)
		}
	}

	win.SelectObject(hdc, old)
	win.DeleteObject(win.HGDIOBJ(titleFont))
	win.DeleteObject(win.HGDIOBJ(pctFont))
}

func overlayWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	o := theOverlay

	switch msg {
	case overlayShowMsg:
		o.place()
		win.InvalidateRect(hwnd, nil, false)
		win.SetTimer(hwnd, overlayTimerID, overlayTick, 0)
		return 0

	case win.WM_TIMER:
		left := o.prune()
		if left == 0 {
			win.KillTimer(hwnd, overlayTimerID)
			win.ShowWindow(hwnd, win.SW_HIDE)
			return 0
		}
		o.lock.Lock()
		changed := left != o.shown
		o.lock.Unlock()
		if changed {
			o.place()
			win.InvalidateRect(hwnd, nil, false)
		}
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
