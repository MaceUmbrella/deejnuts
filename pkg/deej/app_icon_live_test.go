//go:build windows

package deej

import (
	"os"
	"testing"
	"time"
)

// DEEJ_ICON_LIVE=1 go test ./pkg/deej -run TestLiveIconIndex -v
func TestLiveIconIndex(t *testing.T) {
	if os.Getenv("DEEJ_ICON_LIVE") != "1" {
		t.Skip("set DEEJ_ICON_LIVE=1")
	}
	start := time.Now()
	paths := buildExeIndex(time.Now().Add(exeIndexBudget))
	t.Logf("index: %d exes in %v", len(paths), time.Since(start))
	for _, n := range []string{"mcc-win64-shipping.exe", "t6mp.exe", "hellblade2-win64-shipping.exe", "wardogs.exe", "stremio.exe"} {
		p := paths[n]
		if p == "" {
			p = fuzzyExeMatch(n, paths)
		}
		if p == "" {
			t.Logf("%s: NOT FOUND", n)
			continue
		}
		_, ok := exeIconPNG(p, appIconSize)
		via := ""
		if !ok {
			for _, alt := range iconFallbackExes(p) {
				if _, ok = exeIconPNG(alt, appIconSize); ok {
					via = " (via fallback " + alt + ")"
					break
				}
			}
		}
		t.Logf("%s: %s icon=%v%s", n, p, ok, via)
	}
}
