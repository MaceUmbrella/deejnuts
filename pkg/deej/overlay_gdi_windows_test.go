package deej

import (
	"os"
	"testing"
	"time"

	"github.com/lxn/win"
	"go.uber.org/zap"
	"golang.org/x/sys/windows"
)

var procGetGuiResources = user32.NewProc("GetGuiResources")

func gdiObjects(t testing.TB) uintptr {
	cur, _ := windows.GetCurrentProcess()
	n, _, _ := procGetGuiResources.Call(uintptr(cur), 0) // GR_GDIOBJECTS
	return n
}

// TestOverlayPaintGDILeak paints the popup 500 times (all looks, rows and columns, 1 to 3 rows, a mode row) and checks
// that the process does not gain GDI objects. It shows the popup on the screen for a moment.
// Run: DEEJ_LEAK_LIVE=1 go test ./pkg/deej -run TestOverlayPaintGDILeak -v -count=1
func TestOverlayPaintGDILeak(t *testing.T) {
	if os.Getenv("DEEJ_LEAK_LIVE") != "1" {
		t.Skip("set DEEJ_LEAK_LIVE=1")
	}
	o := newVolumeOverlay(zap.NewNop().Sugar())
	vertical := overlayStyle{Position: "bottom-center", Theme: "dark", Accent: [3]byte{0x4c, 0x8d, 0xff}, Direction: overlayDirectionVertical}
	horizontal := vertical
	horizontal.Direction = overlayDirectionHorizontal

	looks := []string{overlayLookAuto, overlayLookDeej, overlayLookWindows11, overlayLookWindows10, overlayLookMacOS, overlayLookMacClassic, overlayLookGnome, overlayLookKDE, overlayLookCinnamon, overlayLookSteam}
	round := func(i int) {
		style := horizontal
		if i%2 == 1 {
			style = vertical
		}
		style.Look = looks[(i/2)%len(looks)] // every look in rows and in columns
		style.Percent = []string{overlayPercentAuto, overlayPercentOn, overlayPercentOff}[(i/3)%3]
		style.Position = []string{"auto", "center"}[(i/7)%2]
		for r := 0; r <= i%3; r++ {
			o.Show(r, "Slider", float32((i*7+r*13)%101)/100, style)
		}
		if i%5 == 0 {
			o.ShowMode(5, "Mode", "Gaming", i%4, 4, style)
		}
		time.Sleep(2 * time.Millisecond) // let the window thread place the popup
		win.SendMessage(o.hwnd, win.WM_PAINT, 0, 0)
	}
	for i := 0; i < 30; i++ { // warm up: fonts and the back buffer are made here
		round(i)
	}
	before := gdiObjects(t)
	for i := 0; i < 500; i++ {
		round(i)
	}
	after := gdiObjects(t)
	t.Logf("GDI objects: before %d, after %d", before, after)
	if after > before+4 {
		t.Errorf("GDI objects grew from %d to %d", before, after)
	}
}
