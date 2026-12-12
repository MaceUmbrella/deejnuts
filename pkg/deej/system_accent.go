package deej

import (
	"fmt"
	"sync"
)

var (
	accentLock     sync.Mutex
	accentCached   string
	accentIsCached bool
)

// accentHexFromABGR turns the DWORD that Windows keeps (0xAABBGGRR) into #rrggbb
func accentHexFromABGR(v uint32) string {
	return fmt.Sprintf("#%02x%02x%02x", byte(v), byte(v>>8), byte(v>>16))
}

// systemAccentHex is the accent color of Windows (#rrggbb). it is read once and kept until
// invalidateSystemAccent runs (Windows tells when the color changes)
func systemAccentHex() string {
	accentLock.Lock()
	defer accentLock.Unlock()
	if !accentIsCached {
		accentCached, accentIsCached = readSystemAccent(), true
	}
	return accentCached
}

// invalidateSystemAccent drops the kept color, so the next read asks Windows again
func invalidateSystemAccent() {
	accentLock.Lock()
	accentIsCached = false
	accentLock.Unlock()
}
