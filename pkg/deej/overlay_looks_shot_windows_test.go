package deej

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"go.uber.org/zap"
)

// captureWindow copies the screen area of a window (as the user sees it, with the alpha applied)
func captureWindow(hwnd win.HWND) (*image.RGBA, error) {
	var r win.RECT
	if !win.GetWindowRect(hwnd, &r) {
		return nil, fmt.Errorf("GetWindowRect failed")
	}
	w, h := r.Right-r.Left, r.Bottom-r.Top
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("empty window rect")
	}
	screen := win.GetDC(0)
	defer win.ReleaseDC(0, screen)
	dc := win.CreateCompatibleDC(screen)
	defer win.DeleteDC(dc)
	bmp := win.CreateCompatibleBitmap(screen, w, h)
	defer win.DeleteObject(win.HGDIOBJ(bmp))
	old := win.SelectObject(dc, win.HGDIOBJ(bmp))
	ok := win.BitBlt(dc, 0, 0, w, h, screen, r.Left, r.Top, win.SRCCOPY|win.CAPTUREBLT)
	win.SelectObject(dc, old) // the bitmap must not be selected while GetDIBits reads it
	if !ok {
		return nil, fmt.Errorf("BitBlt failed")
	}

	var bi win.BITMAPINFO
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth, bi.BmiHeader.BiHeight = w, -h // top-down
	bi.BmiHeader.BiPlanes, bi.BmiHeader.BiBitCount, bi.BmiHeader.BiCompression = 1, 32, win.BI_RGB
	pix := make([]byte, int(w*h)*4)
	if win.GetDIBits(dc, bmp, 0, uint32(h), &pix[0], &bi, win.DIB_RGB_COLORS) == 0 {
		return nil, fmt.Errorf("GetDIBits failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < len(pix); i += 4 { // BGRA to RGBA, opaque
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pix[i+2], pix[i+1], pix[i], 0xff
	}
	return img, nil
}

// TestOverlayLooksScreenshot shows every look (rows with 2 sliders, columns with 3 sliders, a mode
// row; dark and light theme) centered on the screen and saves one PNG of each to DEEJ_SHOT_DIR.
// Run: DEEJ_LEAK_LIVE=1 DEEJ_SHOT_DIR=some\dir go test ./pkg/deej -run TestOverlayLooksScreenshot -v -count=1
func TestOverlayLooksScreenshot(t *testing.T) {
	dir := os.Getenv("DEEJ_SHOT_DIR")
	if os.Getenv("DEEJ_LEAK_LIVE") != "1" || dir == "" {
		t.Skip("set DEEJ_LEAK_LIVE=1 and DEEJ_SHOT_DIR")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	o := newVolumeOverlay(zap.NewNop().Sugar())
	primary := ""
	for _, m := range listMonitors() {
		if m.Primary {
			primary = m.ID
		}
	}

	scenarios := []struct {
		name      string
		direction string
		show      func(style overlayStyle)
	}{
		{"rows", overlayDirectionHorizontal, func(s overlayStyle) {
			o.Show(0, "Music", 0.65, s)
			o.Show(1, "Slider 2 · Spotify", 0.3, s)
		}},
		{"columns", overlayDirectionVertical, func(s overlayStyle) {
			o.Show(0, "Music", 0.8, s)
			o.Show(1, "Games", 0.45, s)
			o.Show(2, "Voice", 0.1, s)
		}},
		{"mode", overlayDirectionHorizontal, func(s overlayStyle) { o.ShowMode(0, "Mode", "Gaming", 1, 4, s) }},
	}

	for _, look := range []string{overlayLookDeej, overlayLookWindows11, overlayLookWindows10, overlayLookMacOS, overlayLookMacClassic, overlayLookGnome, overlayLookKDE, overlayLookCinnamon, overlayLookSteam} {
		for _, theme := range []string{"dark", "light"} {
			for _, sc := range scenarios {
				style := overlayStyle{Position: "center", Theme: theme, Accent: [3]byte{0x4c, 0x8d, 0xff}, Direction: sc.direction, Look: look, Monitor: primary}
				sc.show(style)
				time.Sleep(300 * time.Millisecond)
				img, err := captureWindow(o.hwnd)
				if err != nil {
					t.Fatalf("%s %s %s: %v", look, theme, sc.name, err)
				}
				path := filepath.Join(dir, fmt.Sprintf("%s_%s_%s.png", look, sc.name, theme))
				f, err := os.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, img); err != nil {
					t.Fatal(err)
				}
				f.Close()
				for idx := 0; idx < 3; idx++ {
					o.Remove(idx)
				}
				time.Sleep(250 * time.Millisecond) // the timer hides the popup
			}
		}
	}
}
