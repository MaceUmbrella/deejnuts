package deej

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// looks of the volume popup. "auto" takes the look of the system
const (
	overlayLookAuto       = "auto"
	overlayLookDeej       = "deej"
	overlayLookWindows11  = "windows11"
	overlayLookWindows10  = "windows10"
	overlayLookMacOS      = "macos"
	overlayLookMacClassic = "macos-classic"
	overlayLookGnome      = "gnome"
	overlayLookKDE        = "kde"
	overlayLookCinnamon   = "cinnamon"
	overlayLookSteam      = "steam"
	overlayPositionAuto   = "auto" // the natural place of the look
	overlayPercentAuto    = "auto" // as the look does it
	overlayPercentOn      = "on"
	overlayPercentOff     = "off"
	windows11FirstBuild   = 22000
)

// the names that earlier versions saved
var overlayLookAliases = map[string]string{"mac": overlayLookMacOS, "windows": overlayLookWindows11, "linux": overlayLookGnome}

var overlayLookNames = map[string]bool{
	overlayLookAuto: true, overlayLookDeej: true, overlayLookWindows11: true, overlayLookWindows10: true,
	overlayLookMacOS: true, overlayLookMacClassic: true, overlayLookGnome: true, overlayLookKDE: true,
	overlayLookCinnamon: true, overlayLookSteam: true,
}

// overlayLookOrDefault returns a known look name (old names are mapped), else "auto"
func overlayLookOrDefault(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if a, ok := overlayLookAliases[v]; ok {
		return a
	}
	if overlayLookNames[v] {
		return v
	}
	return overlayLookAuto
}

// overlayPercentOrDefault returns auto, on or off
func overlayPercentOrDefault(v string) string {
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case "true": // viper reads an unquoted on/off as a yes/no value
		return overlayPercentOn
	case "false":
		return overlayPercentOff
	case overlayPercentOn, overlayPercentOff:
		return v
	}
	return overlayPercentAuto
}

// detectSystemLook names the look that matches a system. it is pure, so it can be tested:
//   - windows: osRelease is the build number; 22000 and up is Windows 11
//   - darwin: macVersion "10.x" is the old HUD, anything newer the current one
//   - linux: osRelease is the text of /etc/os-release, xdgDesktop is XDG_CURRENT_DESKTOP
func detectSystemLook(goos, osRelease, xdgDesktop, macVersion string) string {
	switch goos {
	case "windows":
		if build, err := strconv.Atoi(strings.TrimSpace(osRelease)); err == nil && build >= windows11FirstBuild {
			return overlayLookWindows11
		}
		return overlayLookWindows10
	case "darwin":
		if strings.HasPrefix(strings.TrimSpace(macVersion), "10.") {
			return overlayLookMacClassic
		}
		return overlayLookMacOS
	}

	xdg := strings.ToLower(xdgDesktop)
	rel := strings.ToLower(osRelease)
	switch {
	case strings.Contains(xdg, "gamescope") || strings.Contains(xdg, "steam"):
		return overlayLookSteam
	case strings.Contains(xdg, "cinnamon"):
		return overlayLookCinnamon
	case strings.Contains(xdg, "kde"):
		return overlayLookKDE
	case strings.Contains(xdg, "gnome"):
		return overlayLookGnome
	case xdg == "" && strings.Contains(rel, "id=steamos"):
		return overlayLookSteam
	case xdg == "" && strings.Contains(rel, "id=bazzite") && !strings.Contains(rel, "gnome"):
		return overlayLookKDE
	}
	return overlayLookGnome
}

var (
	systemLookOnce sync.Once
	systemLookName string
)

// systemLook is the look of this system, found once
func systemLook() string {
	systemLookOnce.Do(func() {
		release, mac := "", ""
		switch runtime.GOOS {
		case "windows":
			release = strconv.Itoa(windowsBuildNumber())
		case "linux":
			if b, err := os.ReadFile("/etc/os-release"); err == nil {
				release = string(b)
			}
		}
		systemLookName = detectSystemLook(runtime.GOOS, release, os.Getenv("XDG_CURRENT_DESKTOP"), mac)
	})
	return systemLookName
}

// resolveLook turns "auto" into the look of the system
func resolveLook(name string) string {
	if name == overlayLookAuto || name == "" {
		return systemLook()
	}
	return name
}
