package deej

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

	// posted is 1 while a show message waits in the queue: many slider moves make one redraw
	posted int32
	// layoutKey is what the window was last sized for (UI thread only): a new level alone only repaints
	layoutKey string
	// the last placed rectangle and the size of the round region (UI thread only): the region is
	// made again only when its size changes
	placed           win.RECT
	rgnW, rgnH, rgnR int32
	alpha            byte  // window opacity now (UI thread only)
	sizePct          int32 // popup size setting in percent, read with atomics

	// the monitor chosen in the settings, resolved once (UI thread only). monValid is false after a
	// display change; the name is looked up again then, not on each slider move
	monName   string
	monValid  bool
	monFound  bool
	monHandle win.HMONITOR

	// back buffer: everything is drawn here, then copied to the window in one step (UI thread only)
	backDC       win.HDC
	backBmp      win.HBITMAP
	backOld      win.HGDIOBJ
	backW, backH int32

	// fonts, made once per DPI scale (UI thread only)
	fonts     map[[2]int32]win.HFONT
	fontScale int32
	// the icon font face found once: "" = none installed (UI thread only)
	iconFace    string
	iconChecked bool
}

type overlayRow struct {
	title string
	value float32
	at    time.Time

	// a pinned row is a prompt: it shows text instead of a level bar and stays until removed
	pinned bool
	text   string

	// a mode row shows the active mode name and a bar of steps (0 = Default) instead of a level
	mode     bool
	modeName string
	step     int
	steps    int
}

const (
	overlayShowMsg   = win.WM_APP + 1
	overlayTimerID   = 1
	overlayTick      = 150 // ms
	overlayHideAfter = time.Duration(defaultOverlaySeconds * float64(time.Second))

	// logical (96 dpi) sizes
	overlayMinWidth = 300
	overlayMaxWidth = 520

	// vertical layout (columns, like a mixer)
	overlayColMinW = 84
	overlayColMaxW = 168
	overlayColGap  = 6
	overlayColPadX = 14
	overlayColH    = 156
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
	procGetTextFaceW               = gdi32.NewProc("GetTextFaceW")
)

const (
	lwaAlpha     = 0x2
	dtLeft       = 0x0
	dtRight      = 0x2
	dtVCenter    = 0x4
	dtSingleLine = 0x20
	dtCalcRect   = 0x400
	dtNoPrefix   = 0x800
	dtCenter     = 0x1
	dtWordBreak  = 0x10

	wmDwmColorizationColorChanged = 0x0320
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
	if existing := o.rows[idx]; existing != nil && existing.title == title && existing.value == value && o.style == style {
		// nothing to draw again: only keep the row on the screen
		existing.at = time.Now()
		o.lock.Unlock()
		return
	}
	o.rows[idx] = &overlayRow{title: title, value: value, at: time.Now()}
	o.setStyle(style)
	o.lock.Unlock()

	o.post()
}

// ShowMode displays (or updates) the row of the mode selector: the mode name and a bar of
// steps (step 0 = Default). it is a timed row, like Show. safe to call from any goroutine
func (o *volumeOverlay) ShowMode(idx int, title, modeName string, step, steps int, style overlayStyle) {
	o.once.Do(func() { go o.run() })
	<-o.ready

	if o.hwnd == 0 {
		return
	}

	o.lock.Lock()
	existing := o.rows[idx]
	if existing != nil && existing.pinned {
		o.lock.Unlock()
		return
	}
	if existing != nil && existing.mode && existing.title == title && existing.modeName == modeName &&
		existing.step == step && existing.steps == steps && o.style == style {
		existing.at = time.Now()
		o.lock.Unlock()
		return
	}
	o.rows[idx] = &overlayRow{title: title, at: time.Now(), mode: true, modeName: modeName, step: step, steps: steps}
	o.setStyle(style)
	o.lock.Unlock()

	o.post()
}

// post asks the window thread to place and draw the popup, once for all changes since the last time
func (o *volumeOverlay) post() {
	if atomic.CompareAndSwapInt32(&o.posted, 0, 1) {
		win.PostMessage(o.hwnd, overlayShowMsg, 0, 0)
	}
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
	o.setStyle(style)
	o.lock.Unlock()

	o.post()
}

// Remove takes the row of one slider away. the window hides when no row is left
func (o *volumeOverlay) Remove(idx int) {
	if o.hwnd == 0 {
		return
	}

	o.lock.Lock()
	delete(o.rows, idx)
	o.lock.Unlock()

	o.post()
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
	o.hwnd = win.CreateWindowEx(exStyle, className, nil, win.WS_POPUP, 0, 0, overlayMinWidth, 60, 0, 0, instance, nil)
	if o.hwnd == 0 {
		o.logger.Warn("Failed to create overlay window")
		close(o.ready)
		return
	}

	procSetLayeredWindowAttributes.Call(uintptr(o.hwnd), 0, 238, lwaAlpha)
	o.alpha = 238
	close(o.ready)

	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

// scale turns a logical size into pixels: the DPI of the screen times the popup size setting
func (o *volumeOverlay) scale(v int32) int32 {
	dpi := int32(win.GetDpiForWindow(o.hwnd))
	if dpi <= 0 {
		dpi = 96
	}
	pct := atomic.LoadInt32(&o.sizePct)
	if pct <= 0 {
		pct = 100
	}
	return v * dpi * pct / (96 * 100)
}

// hideAfter is how long a row stays after its last move. the caller holds o.lock
func (o *volumeOverlay) hideAfter() time.Duration {
	if o.style.Seconds <= 0 {
		return overlayHideAfter
	}
	return time.Duration(o.style.Seconds * float64(time.Second))
}

// setStyle keeps the style and the size that scale() reads from the UI thread. the caller holds o.lock
func (o *volumeOverlay) setStyle(style overlayStyle) {
	o.setStyle(style)
	atomic.StoreInt32(&o.sizePct, int32(style.Size))
}

// effectiveAlpha is the opacity of the look, lowered by the opacity setting
func effectiveAlpha(lookAlpha byte, opacity int) byte {
	if opacity <= 0 || opacity >= 100 {
		return lookAlpha
	}
	return byte(int(lookAlpha) * opacity / 100)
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
		if !r.pinned && time.Since(r.at) > o.hideAfter() {
			delete(o.rows, i)
		}
	}
	return len(o.rows)
}

// width that fits the longest title on one line (titles are never cut off)
func (o *volumeOverlay) neededWidth(rows []overlayRow, style overlayStyle, l *overlayLook) int32 {
	dc := win.GetDC(o.hwnd)
	defer win.ReleaseDC(o.hwnd, dc)
	font := o.font(l.titleSize, l.titleWeight)
	old := win.SelectObject(dc, win.HGDIOBJ(font))
	defer win.SelectObject(dc, old)

	modeFont := o.font(l.titleSize+2, win.FW_BOLD)

	pad := o.scale(l.padX)
	w := o.scale(l.minW)
	levelExtra := o.iconWidth(l)
	if l.pctShown(style.Percent) {
		levelExtra += o.scale(72)
	}
	for _, r := range rows {
		rect := win.RECT{Right: 4000, Bottom: 100}
		drawText(dc, r.title, &rect, dtSingleLine|dtNoPrefix|dtCalcRect)
		if r.mode {
			// the mode name takes the place of the percent: title, a gap, the name
			win.SelectObject(dc, win.HGDIOBJ(modeFont))
			nameRect := win.RECT{Right: 4000, Bottom: 100}
			drawText(dc, r.modeName, &nameRect, dtSingleLine|dtNoPrefix|dtCalcRect)
			win.SelectObject(dc, win.HGDIOBJ(font))
			if need := rect.Right + nameRect.Right + 2*pad + o.scale(16); need > w {
				w = need
			}
			continue
		}
		if need := rect.Right + 2*pad + levelExtra; need > w {
			w = need
		}
		if r.pinned {
			rect = win.RECT{Right: 4000, Bottom: 100}
			drawText(dc, r.text, &rect, dtSingleLine|dtNoPrefix|dtCalcRect)
			if need := rect.Right + 2*pad; need > w {
				w = need
			}
		}
	}
	if limit := o.scale(overlayMaxWidth); w > limit {
		w = limit
	}
	return w
}

// isVertical tells if the rows draw as columns. only the direction setting decides: a prompt
// (pinned row) never changes it. in the vertical layout, prompts draw as strips above the columns
func isVertical(rows []overlayRow, style overlayStyle) bool {
	return style.Direction == overlayDirectionVertical && len(rows) > 0
}

// splitPinned separates the prompts (pinned rows, kept in order) from the other rows
func splitPinned(rows []overlayRow) (pinned, others []overlayRow) {
	for _, r := range rows {
		if r.pinned {
			pinned = append(pinned, r)
		} else {
			others = append(others, r)
		}
	}
	return pinned, others
}

// columnWidth finds one width for all columns: wide enough that no title needs more than two
// lines, but never more than maxW (the screen limit) allows
func (o *volumeOverlay) columnWidth(rows []overlayRow, maxCol int32, l *overlayLook) int32 {
	dc := win.GetDC(o.hwnd)
	defer win.ReleaseDC(o.hwnd, dc)
	font := o.font(12, l.titleWeight)
	old := win.SelectObject(dc, win.HGDIOBJ(font))
	defer win.SelectObject(dc, old)

	line := win.RECT{Right: 4000, Bottom: 100}
	drawText(dc, "Ag", &line, dtSingleLine|dtNoPrefix|dtCalcRect)
	lineH := line.Bottom - line.Top

	modeFont := o.font(12, win.FW_BOLD)

	colW := o.scale(overlayColMinW)
	for ; colW < o.scale(overlayColMaxW); colW += o.scale(6) {
		fits := true
		for _, r := range rows {
			rect := win.RECT{Right: colW, Bottom: 1000}
			drawText(dc, r.title, &rect, dtCenter|dtWordBreak|dtNoPrefix|dtCalcRect)
			if rect.Bottom-rect.Top > lineH*2 {
				fits = false
				break
			}
			if r.mode {
				win.SelectObject(dc, win.HGDIOBJ(modeFont))
				nameRect := win.RECT{Right: colW, Bottom: 1000}
				drawText(dc, r.modeName, &nameRect, dtCenter|dtWordBreak|dtNoPrefix|dtCalcRect)
				win.SelectObject(dc, win.HGDIOBJ(font))
				if nameRect.Bottom-nameRect.Top > lineH*2 {
					fits = false
					break
				}
			}
		}
		if fits {
			break
		}
	}
	if colW > maxCol {
		colW = maxCol
	}
	return colW
}

// verticalSize returns the column width, the window width and the window height
func (o *volumeOverlay) verticalSize(rows []overlayRow, style overlayStyle, l *overlayLook, availW int32) (colW, w, h int32) {
	n := int32(len(rows))
	gap := o.scale(overlayColGap + int32(style.Spacing))
	padX := o.scale(overlayColPadX)

	maxCol := (availW - 2*padX - gap*(n-1)) / n
	if min := o.scale(40); maxCol < min {
		maxCol = min
	}
	colW = o.columnWidth(rows, maxCol, l)
	w = n*colW + gap*(n-1) + 2*padX
	if limit := availW + 2*o.scale(32); w > limit && limit > 0 {
		// very many sliders on a small screen: never wider than the screen (columns get narrower when drawn)
		w = limit
	}
	return colW, w, o.scale(overlayColH)
}

// position the overlay on the screen the user is looking at, where they chose, sized for its rows
func (o *volumeOverlay) place() {
	rows := o.sortedRows()
	o.lock.Lock()
	style := o.style
	o.shown = len(rows)
	o.lock.Unlock()
	if len(rows) == 0 {
		return
	}

	monitor := o.targetMonitor(style.Monitor)

	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(monitor, &info) {
		return
	}

	l := lookSpec(style.Look)
	position := l.position(style.Position)

	// same rows, titles, place and look as last time: the size can't change, so skip measuring
	key := layoutKey(rows, style, position, monitor, o.scale(100))
	if key == o.layoutKey {
		if !win.IsWindowVisible(o.hwnd) {
			// same size and place as before: show it again, the round region is still right
			p := o.placed
			win.SetWindowPos(o.hwnd, win.HWND_TOPMOST, p.Left, p.Top, p.Right-p.Left, p.Bottom-p.Top, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
		}
		return
	}
	o.layoutKey = key

	work := info.RcWork
	insetX, insetTop, insetBottom := o.scale(orDefault(l.insetX, 32)), o.scale(orDefault(l.insetTop, 32)), o.scale(orDefault(l.insetBottom, 56))
	margin := o.scale(32)

	var w, h int32
	if isVertical(rows, style) {
		pinned, cols := splitPinned(rows)
		stripsH := int32(0)
		if n := int32(len(pinned)); n > 0 {
			stripsH = o.rowsHeight(l, n, 1, style)
			w = o.neededWidth(pinned, style, l)
		}
		if len(cols) > 0 {
			_, colsW, colsH := o.verticalSize(cols, style, l, work.Right-work.Left-2*margin)
			if colsW > w {
				w = colsW
			}
			h = stripsH + colsH
		} else {
			h = stripsH + o.scale(l.padY)
		}
	} else {
		w = o.neededWidth(rows, style, l)
		h = o.rowsHeight(l, int32(len(rows)), 2, style)
	}

	x := work.Left + (work.Right-work.Left-w)/2
	y := work.Top + (work.Bottom-work.Top-h)/2

	switch {
	case strings.HasSuffix(position, "left"):
		x = work.Left + insetX
	case strings.HasSuffix(position, "right"):
		x = work.Right - w - insetX
	}
	switch {
	case strings.HasPrefix(position, "top"):
		y = work.Top + insetTop
	case strings.HasPrefix(position, "bottom"):
		y = work.Bottom - h - insetBottom
	}

	// the round region depends on the size only: make it again only when the size changes
	radius := o.scale(l.corner)
	if w != o.rgnW || h != o.rgnH || radius != o.rgnR {
		rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(radius), uintptr(radius))
		procSetWindowRgn.Call(uintptr(o.hwnd), rgn, 1) // the system owns the region from now on
		o.rgnW, o.rgnH, o.rgnR = w, h, radius
	}

	if alpha := effectiveAlpha(l.alpha, style.Opacity); alpha != o.alpha {
		procSetLayeredWindowAttributes.Call(uintptr(o.hwnd), 0, uintptr(alpha), lwaAlpha)
		o.alpha = alpha
	}

	o.placed = win.RECT{Left: x, Top: y, Right: x + w, Bottom: y + h}
	win.SetWindowPos(o.hwnd, win.HWND_TOPMOST, x, y, w, h, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
}

// rowsHeight is the height of n rows with padY above (and, when padCount is 2, under) them
func (o *volumeOverlay) rowsHeight(l *overlayLook, n, padCount int32, style overlayStyle) int32 {
	return o.scale(l.padY*padCount+l.rowH*n) + o.scale(int32(style.Spacing)*(n-1))
}

// targetMonitor is the monitor for the popup: the one that the user chose in the settings, else
// (or when it is not connected) the one with the active window. the chosen monitor is looked up
// once, and again only after a display change
func (o *volumeOverlay) targetMonitor(name string) win.HMONITOR {
	if name != "" {
		if !o.monValid || o.monName != name {
			o.monName, o.monValid = name, true
			o.monHandle, o.monFound = 0, false
			if m, ok := findMonitor(name, listMonitors()); ok {
				o.monHandle, o.monFound = win.HMONITOR(m.Handle), true
			}
		}
		if o.monFound {
			return o.monHandle
		}
	}
	return win.MonitorFromWindow(win.GetForegroundWindow(), win.MONITOR_DEFAULTTOPRIMARY)
}

// layoutKey sums up everything that sets the popup's size and place (not the levels)
// (position is the place that is used: the one of the look when the setting is "auto")
func layoutKey(rows []overlayRow, style overlayStyle, position string, monitor win.HMONITOR, scale int32) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d|%d|%s|%s|%d|%s|%s|%d", monitor, scale, position, style.Direction, style.Spacing, resolveLook(style.Look), style.Percent, style.Opacity)
	for _, r := range rows {
		fmt.Fprintf(&sb, "\x00%t\x00%s\x00%s", r.pinned, r.title, r.text)
		if r.mode {
			// the size depends on the name and the number of steps, not on the active step
			fmt.Fprintf(&sb, "\x00mode\x00%s\x00%d", r.modeName, r.steps)
		}
	}
	return sb.String()
}

// orDefault is v, or def when v is 0
func orDefault(v, def int32) int32 {
	if v == 0 {
		return def
	}
	return v
}

func rgb(r, g, b byte) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}

func fillRect(hdc win.HDC, rect *win.RECT, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(rect)), brush)
	win.DeleteObject(win.HGDIOBJ(brush))
}

// font returns a cached font. the fonts are made again only when the DPI scale changes
func (o *volumeOverlay) font(size int32, weight int32) win.HFONT {
	if scale := o.scale(100); scale != o.fontScale || o.fonts == nil {
		o.freeFonts()
		o.fonts = map[[2]int32]win.HFONT{}
		o.fontScale = scale
	}
	key := [2]int32{size, weight}
	if f, ok := o.fonts[key]; ok {
		return f
	}
	faceName := "Segoe UI"
	if weight == fontIcon {
		if faceName = o.iconFaceName(); faceName == "" {
			return 0
		}
		weight = win.FW_NORMAL
	}
	lf := win.LOGFONT{LfHeight: -o.scale(size), LfWeight: weight, LfQuality: win.CLEARTYPE_QUALITY}
	face, _ := syscall.UTF16FromString(faceName)
	copy(lf.LfFaceName[:], face)
	f := win.CreateFontIndirect(&lf)
	o.fonts[key] = f
	return f
}

// iconFaceName finds (once) which icon font is installed: Segoe Fluent Icons, else Segoe MDL2 Assets.
// "" means neither exists, so the popup has no icon
func (o *volumeOverlay) iconFaceName() string {
	if o.iconChecked {
		return o.iconFace
	}
	o.iconChecked = true
	dc := win.GetDC(o.hwnd)
	defer win.ReleaseDC(o.hwnd, dc)
	for _, name := range []string{"Segoe Fluent Icons", "Segoe MDL2 Assets"} {
		lf := win.LOGFONT{LfHeight: -16, LfWeight: win.FW_NORMAL}
		face, _ := syscall.UTF16FromString(name)
		copy(lf.LfFaceName[:], face)
		f := win.CreateFontIndirect(&lf)
		old := win.SelectObject(dc, win.HGDIOBJ(f))
		var got [64]uint16
		procGetTextFaceW.Call(uintptr(dc), uintptr(len(got)), uintptr(unsafe.Pointer(&got[0])))
		win.SelectObject(dc, old)
		win.DeleteObject(win.HGDIOBJ(f))
		if strings.EqualFold(syscall.UTF16ToString(got[:]), name) {
			o.iconFace = name
			break
		}
	}
	return o.iconFace
}

// iconWidth is the room that the speaker icon takes left of the bar (0 when the look has no icon,
// no icon font is installed, or the icon is the big one of a tile)
func (o *volumeOverlay) iconWidth(l *overlayLook) int32 {
	if !l.showIcon || l.tile || o.font(l.iconSize, fontIcon) == 0 {
		return 0
	}
	return o.scale(l.iconSize + 8)
}

func (o *volumeOverlay) freeFonts() {
	for _, f := range o.fonts {
		win.DeleteObject(win.HGDIOBJ(f))
	}
	o.fonts = nil
}

// freeBackBuffer deletes the back buffer (the next paint makes a new one)
func (o *volumeOverlay) freeBackBuffer() {
	if o.backDC != 0 {
		win.SelectObject(o.backDC, o.backOld)
		win.DeleteObject(win.HGDIOBJ(o.backBmp))
		win.DeleteDC(o.backDC)
	}
	o.backDC, o.backBmp, o.backOld, o.backW, o.backH = 0, 0, 0, 0, 0
}

// backBuffer returns a memory DC of the given size. it is kept between paints and made again only
// when the size changes
func (o *volumeOverlay) backBuffer(hdc win.HDC, w, h int32) win.HDC {
	if o.backDC != 0 && o.backW == w && o.backH == h {
		return o.backDC
	}
	o.freeBackBuffer()
	dc := win.CreateCompatibleDC(hdc)
	if dc == 0 {
		return 0
	}
	bmp := win.CreateCompatibleBitmap(hdc, w, h)
	if bmp == 0 {
		win.DeleteDC(dc)
		return 0
	}
	o.backDC, o.backBmp, o.backOld, o.backW, o.backH = dc, bmp, win.SelectObject(dc, win.HGDIOBJ(bmp)), w, h
	return dc
}

func drawText(hdc win.HDC, text string, rect *win.RECT, format uint32) {
	u, _ := syscall.UTF16FromString(text)
	procDrawTextW.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(rect)), uintptr(format))
}

func (o *volumeOverlay) paint() {
	var ps win.PAINTSTRUCT
	winDC := win.BeginPaint(o.hwnd, &ps)
	defer win.EndPaint(o.hwnd, &ps)

	rows := o.sortedRows()
	o.lock.Lock()
	style := o.style
	o.lock.Unlock()

	colors := style.colors()
	l := lookSpec(style.Look)

	var client win.RECT
	win.GetClientRect(o.hwnd, &client)
	if client.Right <= 0 || client.Bottom <= 0 {
		return
	}

	// draw into the back buffer and copy it in one step: the window never shows a half-drawn frame
	hdc := o.backBuffer(winDC, client.Right, client.Bottom)
	if hdc == 0 {
		hdc = winDC
	}

	fillRect(hdc, &client, colors.background)

	if isVertical(rows, style) {
		pinned, cols := splitPinned(rows)
		top := int32(0)
		if len(pinned) > 0 {
			o.paintRows(hdc, pinned, client, colors, style, l)
			top = o.rowsHeight(l, int32(len(pinned)), 1, style)
		}
		if len(cols) > 0 {
			o.paintColumns(hdc, cols, client, colors, style, l, top)
		}
	} else {
		o.paintRows(hdc, rows, client, colors, style, l)
	}

	if hdc != winDC {
		win.BitBlt(winDC, 0, 0, client.Right, client.Bottom, hdc, 0, 0, win.SRCCOPY)
	}
}

// fillRound fills a rectangle with fully round ends (a pill, or a circle when it is square)
func fillRound(hdc win.HDC, r *win.RECT, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	oldBrush := win.SelectObject(hdc, win.HGDIOBJ(brush))
	oldPen := win.SelectObject(hdc, win.GetStockObject(win.NULL_PEN))
	d := r.Right - r.Left
	if h := r.Bottom - r.Top; h < d {
		d = h
	}
	win.RoundRect(hdc, r.Left, r.Top, r.Right+1, r.Bottom+1, d, d)
	win.SelectObject(hdc, oldPen)
	win.SelectObject(hdc, oldBrush)
	win.DeleteObject(win.HGDIOBJ(brush))
}

// fillBar fills a bar part: with round ends when the look has them
func fillBar(hdc win.HDC, r *win.RECT, color uintptr, l *overlayLook) {
	if l.roundBar {
		fillRound(hdc, r, color)
		return
	}
	fillRect(hdc, r, color)
}

// drawIcon draws the speaker glyph for a level in rect (the icon font must be in the DC)
func drawIcon(hdc win.HDC, v float32, rect *win.RECT) {
	drawText(hdc, speakerGlyph(v), rect, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
}

// pctText is the percent of a level: "65%", or "65" when the look shows the number only
func pctText(v float32, plain bool) string {
	if plain {
		return strconv.Itoa(int(v*100 + 0.5))
	}
	return strconv.Itoa(int(v*100+0.5)) + "%"
}

// paintRows draws the rows one under the other
func (o *volumeOverlay) paintRows(hdc win.HDC, rows []overlayRow, client win.RECT, colors overlayColors, style overlayStyle, l *overlayLook) {
	pad := o.scale(l.padX)
	win.SetBkMode(hdc, win.TRANSPARENT)
	titleFont := o.font(l.titleSize, l.titleWeight)
	pctFont := o.font(l.pctSize, l.pctWeight)
	modeFont := o.font(l.titleSize+2, win.FW_BOLD)
	iconW := o.iconWidth(l)
	var iconFont win.HFONT
	if l.showIcon {
		iconFont = o.font(l.iconSize, fontIcon) // 0 when no icon font is installed
	}
	showPct := l.pctShown(style.Percent)
	align := uint32(dtLeft)
	if l.tile {
		align = dtCenter
	}
	titleLeft, barLeft := pad, pad+iconW
	if l.iconSpan {
		titleLeft = barLeft
	}
	old := win.SelectObject(hdc, win.HGDIOBJ(titleFont))
	win.SetTextColor(hdc, win.COLORREF(colors.text))

	for i, r := range rows {
		top := o.scale(l.padY+l.rowH*int32(i)) + o.scale(int32(style.Spacing)*int32(i))
		titleTop := top + o.scale(l.titleTop)

		if r.pinned {
			win.SelectObject(hdc, win.HGDIOBJ(titleFont))
			titleRect := win.RECT{Left: pad, Top: titleTop, Right: client.Right - pad, Bottom: titleTop + o.scale(24)}
			drawText(hdc, r.title, &titleRect, align|dtVCenter|dtSingleLine|dtNoPrefix)
			textRect := win.RECT{Left: pad, Top: titleTop + o.scale(24), Right: client.Right - pad, Bottom: titleTop + o.scale(48)}
			drawText(hdc, r.text, &textRect, align|dtVCenter|dtSingleLine|dtNoPrefix)
			continue
		}

		barTop := top + o.scale(l.barTop)

		if r.mode {
			bar := win.RECT{Left: pad, Top: barTop, Right: client.Right - pad, Bottom: barTop + o.scale(l.barH)}
			win.SelectObject(hdc, win.HGDIOBJ(modeFont))
			if l.tile {
				// the mode name takes the place of the big icon, the title is under it
				nameRect := win.RECT{Left: pad, Top: top + o.scale(l.iconTop), Right: client.Right - pad, Bottom: top + o.scale(l.iconTop+l.iconBox)}
				drawText(hdc, r.modeName, &nameRect, dtCenter|dtVCenter|dtWordBreak|dtNoPrefix)
				win.SelectObject(hdc, win.HGDIOBJ(titleFont))
				titleRect := win.RECT{Left: pad, Top: titleTop, Right: client.Right - pad, Bottom: titleTop + o.scale(l.titleH)}
				drawText(hdc, r.title, &titleRect, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
				o.paintSteps(hdc, bar, r, colors, l, false)
				continue
			}
			// title on the left, mode name on the right, a bar of steps (Default on the left)
			nameRect := win.RECT{Right: 4000, Bottom: 100}
			drawText(hdc, r.modeName, &nameRect, dtSingleLine|dtNoPrefix|dtCalcRect)
			nameW := nameRect.Right - nameRect.Left
			nameBox := win.RECT{Left: client.Right - pad - nameW - o.scale(2), Top: titleTop - o.scale(2), Right: client.Right - pad, Bottom: titleTop + o.scale(30)}
			if nameBox.Left < pad {
				nameBox.Left = pad
			}
			drawText(hdc, r.modeName, &nameBox, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)

			win.SelectObject(hdc, win.HGDIOBJ(titleFont))
			titleRect := win.RECT{Left: pad, Top: titleTop, Right: nameBox.Left - o.scale(12), Bottom: titleTop + o.scale(l.titleH)}
			drawText(hdc, r.title, &titleRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)

			o.paintSteps(hdc, bar, r, colors, l, false)
			continue
		}

		// title on the left, percentage on the right (at the top, or at the end of the bar)
		win.SelectObject(hdc, win.HGDIOBJ(titleFont))
		titleRight := client.Right - pad
		if showPct && !l.pctInline && !l.tile {
			titleRight -= o.scale(64)
		}
		titleRect := win.RECT{Left: titleLeft, Top: titleTop, Right: titleRight, Bottom: titleTop + o.scale(l.titleH)}
		drawText(hdc, r.title, &titleRect, align|dtVCenter|dtSingleLine|dtNoPrefix)

		barH := o.scale(l.barH)
		track := win.RECT{Left: barLeft, Top: barTop, Right: client.Right - pad, Bottom: barTop + barH}
		mid := barTop + barH/2

		if showPct {
			win.SelectObject(hdc, win.HGDIOBJ(pctFont))
			pct := pctText(r.value, l.pctPlain)
			if l.pctInline {
				pctW := o.scale(44)
				drawText(hdc, pct, &win.RECT{Left: client.Right - pad - pctW, Top: mid - o.scale(14), Right: client.Right - pad, Bottom: mid + o.scale(14)}, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)
				track.Right -= pctW + o.scale(10)
			} else {
				pctRect := win.RECT{Left: client.Right - pad - o.scale(80), Top: top + o.scale(6), Right: client.Right - pad, Bottom: top + o.scale(38)}
				drawText(hdc, pct, &pctRect, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)
			}
		}

		if iconFont != 0 {
			win.SelectObject(hdc, win.HGDIOBJ(iconFont))
			switch {
			case l.tile:
				drawIcon(hdc, r.value, &win.RECT{Left: pad, Top: top + o.scale(l.iconTop), Right: client.Right - pad, Bottom: top + o.scale(l.iconTop+l.iconBox)})
			case l.iconSpan:
				drawIcon(hdc, r.value, &win.RECT{Left: pad, Top: top, Right: pad + iconW, Bottom: top + o.scale(l.rowH)})
			default:
				half := o.scale(l.iconSize+8) / 2
				drawIcon(hdc, r.value, &win.RECT{Left: pad, Top: mid - half, Right: pad + iconW, Bottom: mid + half})
			}
		}

		// level bar
		if l.segments > 0 {
			o.paintSegments(hdc, track, l.segments, 0, int32(r.value*float32(l.segments)+0.5), o.scale(l.segGap), false, false, colors, l)
			continue
		}
		fillBar(hdc, &track, colors.track, l)
		fill := track
		fill.Right = track.Left + int32(float32(track.Right-track.Left)*r.value)
		if fill.Right > fill.Left {
			if l.roundBar && fill.Right-fill.Left < barH {
				fill.Right = fill.Left + barH // a round fill is never narrower than it is tall
			}
			fillBar(hdc, &fill, colors.fill, l)
		}
		if l.thumb > 0 {
			d := o.scale(l.thumb)
			cx := fill.Right
			if cx < track.Left+d/2 {
				cx = track.Left + d/2
			}
			if cx > track.Right-d/2 {
				cx = track.Right - d/2
			}
			ring := win.RECT{Left: cx - d/2, Top: mid - d/2, Right: cx - d/2 + d, Bottom: mid - d/2 + d}
			fillRound(hdc, &ring, colors.text)
			inner := o.scale(l.thumb - 6) // a ring in the text color around a dot in the fill color
			dot := win.RECT{Left: cx - inner/2, Top: mid - inner/2, Right: cx - inner/2 + inner, Bottom: mid - inner/2 + inner}
			fillRound(hdc, &dot, colors.fill)
		}
	}

	win.SelectObject(hdc, old)
}

// paintSegments fills area with n equal blocks side by side (or one under the other when vertical).
// the blocks lo to hi-1 have the fill color, the others the track color. block 0 is at the left or
// the top (at the bottom when fromEnd is set)
func (o *volumeOverlay) paintSegments(hdc win.HDC, area win.RECT, n, lo, hi, gap int32, vertical, fromEnd bool, colors overlayColors, l *overlayLook) {
	if n < 1 {
		return
	}
	total := area.Right - area.Left
	if vertical {
		total = area.Bottom - area.Top
	}
	seg := (total - gap*(n-1)) / n
	if seg < 1 {
		seg = 1
	}
	for i := int32(0); i < n; i++ {
		start := i * (seg + gap)
		cell := area
		switch {
		case vertical && fromEnd:
			cell.Bottom = area.Bottom - start
			cell.Top = cell.Bottom - seg
		case vertical:
			cell.Top = area.Top + start
			cell.Bottom = cell.Top + seg
		default:
			cell.Left = area.Left + start
			cell.Right = cell.Left + seg
		}
		color := colors.track
		if i >= lo && i < hi {
			color = colors.fill
		}
		fillBar(hdc, &cell, color, l)
	}
}

// paintSteps draws the steps of a mode row as blocks. the first block (Default) is on the left or at
// the top. the active one has the fill color
func (o *volumeOverlay) paintSteps(hdc win.HDC, area win.RECT, r overlayRow, colors overlayColors, l *overlayLook, vertical bool) {
	gap := o.scale(3)
	if vertical {
		gap = o.scale(2)
	}
	o.paintSegments(hdc, area, int32(r.steps), int32(r.step), int32(r.step)+1, gap, vertical, false, colors, l)
}

// paintColumns draws the rows side by side: percent (or the speaker icon) on top, a vertical level
// bar, the title under it. top is how far down the columns start (prompt strips can be above them)
func (o *volumeOverlay) paintColumns(hdc win.HDC, rows []overlayRow, client win.RECT, colors overlayColors, style overlayStyle, l *overlayLook, top int32) {
	win.SetBkMode(hdc, win.TRANSPARENT)
	titleFont := o.font(12, l.titleWeight)
	pctFont := o.font(l.pctSize-2, l.pctWeight)
	modeFont := o.font(12, win.FW_BOLD)
	showPct := l.pctShown(style.Percent)
	var iconFont win.HFONT
	if !showPct && l.showIcon {
		size := l.iconSize
		if l.tile {
			size = 22 // the big icon of a tile does not fit above a column
		}
		iconFont = o.font(size, fontIcon) // 0 when no icon font is installed
	}
	old := win.SelectObject(hdc, win.HGDIOBJ(titleFont))
	win.SetTextColor(hdc, win.COLORREF(colors.text))

	gap := o.scale(overlayColGap + int32(style.Spacing))
	padX := o.scale(overlayColPadX)
	n := int32(len(rows))
	colW := (client.Right - 2*padX - gap*(n-1)) / n

	for i, r := range rows {
		left := padX + int32(i)*(colW+gap)

		if r.mode {
			// mode name on top (may wrap to two lines), a stack of steps (Default at the top)
			win.SelectObject(hdc, win.HGDIOBJ(modeFont))
			nameRect := win.RECT{Left: left, Top: top + o.scale(4), Right: left + colW, Bottom: top + o.scale(36)}
			drawText(hdc, r.modeName, &nameRect, dtCenter|dtVCenter|dtWordBreak|dtNoPrefix)
			barW := o.scale(18)
			o.paintSteps(hdc, win.RECT{Left: left + (colW-barW)/2, Top: top + o.scale(40), Right: left + (colW+barW)/2, Bottom: top + o.scale(104)}, r, colors, l, true)
		} else {
			topRect := win.RECT{Left: left, Top: top + o.scale(10), Right: left + colW, Bottom: top + o.scale(34)}
			if showPct {
				win.SelectObject(hdc, win.HGDIOBJ(pctFont))
				drawText(hdc, pctText(r.value, l.pctPlain), &topRect, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
			} else if iconFont != 0 {
				win.SelectObject(hdc, win.HGDIOBJ(iconFont))
				drawIcon(hdc, r.value, &topRect)
			}

			barW := o.scale(l.colBarW)
			track := win.RECT{Left: left + (colW-barW)/2, Top: top + o.scale(40), Right: left + (colW+barW)/2, Bottom: top + o.scale(104)}
			if l.segments > 0 {
				o.paintSegments(hdc, track, l.segments, 0, int32(r.value*float32(l.segments)+0.5), o.scale(1), true, true, colors, l)
			} else {
				fillBar(hdc, &track, colors.track, l)
				fill := track
				fill.Top = track.Bottom - int32(float32(track.Bottom-track.Top)*r.value)
				if fill.Top < fill.Bottom {
					if l.roundBar && fill.Bottom-fill.Top < barW {
						fill.Top = fill.Bottom - barW
					}
					fillBar(hdc, &fill, colors.fill, l)
				}
			}
		}

		win.SelectObject(hdc, win.HGDIOBJ(titleFont))
		titleRect := win.RECT{Left: left, Top: top + o.scale(110), Right: left + colW, Bottom: top + o.scale(overlayColH-6)}
		drawText(hdc, r.title, &titleRect, dtCenter|dtWordBreak|dtNoPrefix)
	}

	win.SelectObject(hdc, old)
}

func overlayWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	o := theOverlay

	switch msg {
	case overlayShowMsg:
		atomic.StoreInt32(&o.posted, 0)
		o.place()
		win.InvalidateRect(hwnd, nil, false)
		win.SetTimer(hwnd, overlayTimerID, overlayTick, 0)
		return 0

	case win.WM_TIMER:
		left := o.prune()
		if left == 0 {
			win.KillTimer(hwnd, overlayTimerID)
			win.ShowWindow(hwnd, win.SW_HIDE)
			o.freeBackBuffer() // hidden most of the time: do not keep the bitmap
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

	case wmDwmColorizationColorChanged, win.WM_SETTINGCHANGE:
		// the accent color of Windows may have changed: read it again at the next popup
		invalidateSystemAccent()
		o.layoutKey = ""
		return 0

	case win.WM_DISPLAYCHANGE:
		// monitors came or went, or their size changed: look up the chosen monitor again and place again
		o.monValid = false
		o.layoutKey = ""
		return 0
	}

	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

type overlayColors struct {
	background, text, track, fill uintptr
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
