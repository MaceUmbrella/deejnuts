package deej

import (
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

// setStyle once called itself without end (stack overflow on the first slider move)
func TestOverlaySetStyleStoresStyleAndSize(t *testing.T) {
	o := &volumeOverlay{}
	style := overlayStyle{Size: 150, Opacity: 60, Seconds: 2.5}
	o.setStyle(style)
	if o.style != style {
		t.Fatalf("style = %+v, want %+v", o.style, style)
	}
	if got := atomic.LoadInt32(&o.sizePct); got != 150 {
		t.Fatalf("sizePct = %d, want 150", got)
	}
}

// TestOverlayShowPathsOnRealWindow calls Show, ShowMode and ShowPinned on a real popup window, so a
// crash in this path (the setStyle recursion of 09f27a9) fails the test run. It needs no monitor but
// the primary one. The popup is almost see-through (opacity 1%), never takes focus, passes clicks
// through and goes away after 0.1 s. It is skipped when Windows does not give a window.
func TestOverlayShowPathsOnRealWindow(t *testing.T) {
	o := newVolumeOverlay(zap.NewNop().Sugar())
	style := overlayStyle{Position: "bottom-center", Theme: "dark", Opacity: 1, Seconds: 0.1, Size: 100}
	o.Show(0, "Slider", 0.5, style)
	if o.hwnd == 0 {
		t.Skip("Windows did not create the popup window (no desktop or the class is already used)")
	}

	o.ShowMode(1, "Mode", "Gaming", 1, 3, style)
	o.ShowPinned(2, "Locked", "Move the slider to the sound level", style)
	o.Show(0, "Slider", 0.75, style) // again with a new value: the update path

	o.lock.Lock()
	rows, sizePct, savedStyle := len(o.rows), atomic.LoadInt32(&o.sizePct), o.style
	o.lock.Unlock()
	if rows != 3 || sizePct != 100 || savedStyle != style {
		t.Fatalf("rows=%d sizePct=%d style=%+v", rows, sizePct, savedStyle)
	}

	o.Remove(2) // the pinned row stays until it is removed; the timed rows end by themselves
	deadline := time.Now().Add(5 * time.Second)
	for {
		o.lock.Lock()
		left := len(o.rows)
		o.lock.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d rows are still there after 5 s", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
