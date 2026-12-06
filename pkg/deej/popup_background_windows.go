package deej

import (
	"reflect"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
)

// setWebViewBackground sets the color WebView2 shows where the page has not painted yet (0xRRGGBB).
// go-webview2 does not expose the controller, so this reads its private field. without it the
// default is white: a popup that resizes shows a white flash in the new area before the page
// paints there. must run on the window's thread. failure is harmless (the old default stays)
func setWebViewBackground(w webview2.WebView, rgb uint32) {
	defer func() { recover() }()

	browser := reflect.ValueOf(w).Elem().FieldByName("browser")
	if !browser.IsValid() || browser.IsNil() {
		return
	}
	chromium := browser.Elem() // *edge.Chromium
	ctl := reflect.NewAt(chromium.Elem().FieldByName("controller").Type(),
		unsafe.Pointer(chromium.Elem().FieldByName("controller").UnsafeAddr())).Elem()
	if ctl.IsNil() {
		return
	}
	controller := (*edge.ICoreWebView2Controller)(unsafe.Pointer(ctl.Pointer()))
	c2 := controller.GetICoreWebView2Controller2()
	if c2 == nil {
		return
	}
	c2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb)})
}
