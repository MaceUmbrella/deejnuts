package deej

import (
	"sync/atomic"
	"testing"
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
