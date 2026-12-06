//go:build linux && legacy_appindicator

package systray

/*
#cgo linux CFLAGS: -DLEGACY_APPINDICATOR
#cgo linux pkg-config: gtk+-3.0 appindicator3-0.1
*/
import "C"
