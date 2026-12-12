package deej

import (
	"fmt"
	"runtime"
	"sort"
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
	overlayHideAfter = 1400 * time.Millisecond

	// logical (96 dpi) sizes
	overlayMinWidth = 300
	overlayMaxWidth = 520
	overlayPadY     = 8
	overlayRowH     = 60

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
	o.style = style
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
	o.style = style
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
	o.style = style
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
	defer win.SelectObject(dc, old)

	modeFont := o.font(16, win.FW_BOLD)

	w := o.scale(overlayMinWidth)
	for _, r := range rows {
		rect := win.RECT{Right: 4000, Bottom: 100}
		drawText(dc, r.title, &rect, dtSingleLine|dtNoPrefix|dtCalcRect)
		if r.mode {
			// the mode name takes the place of the percent: title, a gap, the name
			win.SelectObject(dc, win.HGDIOBJ(modeFont))
			nameRect := win.RECT{Right: 4000, Bottom: 100}
			drawText(dc, r.modeName, &nameRect, dtSingleLine|dtNoPrefix|dtCalcRect)
			win.SelectObject(dc, win.HGDIOBJ(font))
			if need := rect.Right + nameRect.Right + o.scale(18*2+16); need > w {
				w = need
			}
			continue
		}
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
func (o *volumeOverlay) columnWidth(rows []overlayRow, maxCol int32) int32 {
	dc := win.GetDC(o.hwnd)
	defer win.ReleaseDC(o.hwnd, dc)
	font := o.font(12, win.FW_SEMIBOLD)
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
func (o *volumeOverlay) verticalSize(rows []overlayRow, style overlayStyle, availW int32) (colW, w, h int32) {
	n := int32(len(rows))
	gap := o.scale(overlayColGap + int32(style.Spacing))
	padX := o.scale(overlayColPadX)

	maxCol := (availW - 2*padX - gap*(n-1)) / n
	if min := o.scale(40); maxCol < min {
		maxCol = min
	}
	colW = o.columnWidth(rows, maxCol)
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
	position := o.style.Position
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

	// same rows, titles, place and look as last time: the size can't change, so skip measuring
	key := layoutKey(rows, style, monitor, o.scale(100))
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
	margin := o.scale(32)

	var w, h int32
	if isVertical(rows, style) {
		pinned, cols := splitPinned(rows)
		stripsH := int32(0)
		if n := int32(len(pinned)); n > 0 {
			stripsH = o.scale(overlayPadY+overlayRowH*n) + o.scale(int32(style.Spacing)*(n-1))
			w = o.neededWidth(pinned)
		}
		if len(cols) > 0 {
			_, colsW, colsH := o.verticalSize(cols, style, work.Right-work.Left-2*margin)
			if colsW > w {
				w = colsW
			}
			h = stripsH + colsH
		} else {
			h = stripsH + o.scale(overlayPadY)
		}
	} else {
		w = o.neededWidth(rows)
		h = o.scale(overlayPadY*2+overlayRowH*int32(len(rows))) + o.scale(int32(style.Spacing)*int32(len(rows)-1))
	}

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

	// the round region depends on the size only: make it again only when the size changes
	radius := o.scale(14)
	if w != o.rgnW || h != o.rgnH || radius != o.rgnR {
		rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(radius), uintptr(radius))
		procSetWindowRgn.Call(uintptr(o.hwnd), rgn, 1) // the system owns the region from now on
		o.rgnW, o.rgnH, o.rgnR = w, h, radius
	}

	o.placed = win.RECT{Left: x, Top: y, Right: x + w, Bottom: y + h}
	win.SetWindowPos(o.hwnd, win.HWND_TOPMOST, x, y, w, h, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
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
func layoutKey(rows []overlayRow, style overlayStyle, monitor win.HMONITOR, scale int32) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d|%d|%s|%s|%d", monitor, scale, style.Position, style.Direction, style.Spacing)
	for _, r := range rows {
		fmt.Fprintf(&sb, "\x00%t\x00%s\x00%s", r.pinned, r.title, r.text)
		if r.mode {
			// the size depends on the name and the number of steps, not on the active step
			fmt.Fprintf(&sb, "\x00mode\x00%s\x00%d", r.modeName, r.steps)
		}
	}
	return sb.String()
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
	lf := win.LOGFONT{LfHeight: -o.scale(size), LfWeight: weight, LfQuality: win.CLEARTYPE_QUALITY}
	face, _ := syscall.UTF16FromString("Segoe UI")
	copy(lf.LfFaceName[:], face)
	f := win.CreateFontIndirect(&lf)
	o.fonts[key] = f
	return f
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
			o.paintRows(hdc, pinned, client, colors, style)
			n := int32(len(pinned))
			top = o.scale(overlayPadY+overlayRowH*n) + o.scale(int32(style.Spacing)*(n-1))
		}
		if len(cols) > 0 {
			o.paintColumns(hdc, cols, client, colors, style, top)
		}
	} else {
		o.paintRows(hdc, rows, client, colors, style)
	}

	if hdc != winDC {
		win.BitBlt(winDC, 0, 0, client.Right, client.Bottom, hdc, 0, 0, win.SRCCOPY)
	}
}

// paintRows draws the rows one under the other
func (o *volumeOverlay) paintRows(hdc win.HDC, rows []overlayRow, client win.RECT, colors overlayColors, style overlayStyle) {
	pad := o.scale(18)
	win.SetBkMode(hdc, win.TRANSPARENT)
	titleFont := o.font(14, win.FW_SEMIBOLD)
	pctFont := o.font(20, win.FW_BOLD)
	modeFont := o.font(16, win.FW_BOLD)
	old := win.SelectObject(hdc, win.HGDIOBJ(titleFont))
	win.SetTextColor(hdc, win.COLORREF(colors.text))

	for i, r := range rows {
		top := o.scale(overlayPadY+overlayRowH*int32(i)) + o.scale(int32(style.Spacing)*int32(i))

		if r.pinned {
			win.SelectObject(hdc, win.HGDIOBJ(titleFont))
			titleRect := win.RECT{Left: pad, Top: top + o.scale(8), Right: client.Right - pad, Bottom: top + o.scale(32)}
			drawText(hdc, r.title, &titleRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
			textRect := win.RECT{Left: pad, Top: top + o.scale(32), Right: client.Right - pad, Bottom: top + o.scale(56)}
			drawText(hdc, r.text, &textRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
			continue
		}

		if r.mode {
			// title on the left, mode name on the right, a bar of steps (Default on the left)
			win.SelectObject(hdc, win.HGDIOBJ(modeFont))
			nameRect := win.RECT{Right: 4000, Bottom: 100}
			drawText(hdc, r.modeName, &nameRect, dtSingleLine|dtNoPrefix|dtCalcRect)
			nameW := nameRect.Right - nameRect.Left
			nameBox := win.RECT{Left: client.Right - pad - nameW - o.scale(2), Top: top + o.scale(6), Right: client.Right - pad, Bottom: top + o.scale(38)}
			if nameBox.Left < pad {
				nameBox.Left = pad
			}
			drawText(hdc, r.modeName, &nameBox, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)

			win.SelectObject(hdc, win.HGDIOBJ(titleFont))
			titleRect := win.RECT{Left: pad, Top: top + o.scale(8), Right: nameBox.Left - o.scale(12), Bottom: top + o.scale(36)}
			drawText(hdc, r.title, &titleRect, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)

			barTop := top + o.scale(44)
			o.paintSteps(hdc, win.RECT{Left: pad, Top: barTop, Right: client.Right - pad, Bottom: barTop + o.scale(8)}, r, colors, false)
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
}

// paintSteps fills area with equal segments side by side (or one under the other when vertical).
// the first segment (Default) is on the left or at the top. the active one has the accent color
func (o *volumeOverlay) paintSteps(hdc win.HDC, area win.RECT, r overlayRow, colors overlayColors, vertical bool) {
	if r.steps < 1 {
		return
	}
	n := int32(r.steps)
	gap := o.scale(3)
	if vertical {
		gap = o.scale(2)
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
		if vertical {
			cell.Top = area.Top + start
			cell.Bottom = cell.Top + seg
		} else {
			cell.Left = area.Left + start
			cell.Right = cell.Left + seg
		}
		color := colors.track
		if int(i) == r.step {
			color = colors.accent
		}
		fillRect(hdc, &cell, color)
	}
}

// paintColumns draws the rows side by side: percent on top, a vertical level bar, the title under it.
// top is how far down the columns start (prompt strips can be above them)
func (o *volumeOverlay) paintColumns(hdc win.HDC, rows []overlayRow, client win.RECT, colors overlayColors, style overlayStyle, top int32) {
	win.SetBkMode(hdc, win.TRANSPARENT)
	titleFont := o.font(12, win.FW_SEMIBOLD)
	pctFont := o.font(18, win.FW_BOLD)
	modeFont := o.font(12, win.FW_BOLD)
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
			o.paintSteps(hdc, win.RECT{Left: left + (colW-barW)/2, Top: top + o.scale(40), Right: left + (colW+barW)/2, Bottom: top + o.scale(104)}, r, colors, true)
		} else {
			win.SelectObject(hdc, win.HGDIOBJ(pctFont))
			pctRect := win.RECT{Left: left, Top: top + o.scale(10), Right: left + colW, Bottom: top + o.scale(34)}
			drawText(hdc, fmt.Sprintf("%d%%", int(r.value*100+0.5)), &pctRect, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)

			barW := o.scale(10)
			track := win.RECT{Left: left + (colW-barW)/2, Top: top + o.scale(40), Right: left + (colW+barW)/2, Bottom: top + o.scale(104)}
			fillRect(hdc, &track, colors.track)
			fill := track
			fill.Top = track.Bottom - int32(float32(track.Bottom-track.Top)*r.value)
			if fill.Top < fill.Bottom {
				fillRect(hdc, &fill, colors.accent)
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

	case win.WM_DISPLAYCHANGE:
		// monitors came or went, or their size changed: look up the chosen monitor again and place again
		o.monValid = false
		o.layoutKey = ""
		return 0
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
