//go:build linux && !legacy_appindicator

package systray

// most current distros ship Ayatana AppIndicator (libayatana-appindicator3-dev).
// build with -tags legacy_appindicator to use the older libappindicator3 instead

/*
#cgo linux pkg-config: gtk+-3.0 ayatana-appindicator3-0.1
*/
import "C"
