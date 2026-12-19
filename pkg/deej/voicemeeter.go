package deej

import (
	"path/filepath"
	"strings"
)

// Voicemeeter is controlled through its remote API (Windows only). Targets: vm:strip0-7, vm:bus0-7.

const (
	vmDefaultDir     = `C:\Program Files (x86)\VB\Voicemeeter`
	vmUninstallKey   = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\VB:Voicemeeter {17359A74-1236-5467}`
	vmDLLName        = "VoicemeeterRemote64.dll"
	vmStatusNoInstal = "Voicemeeter is not installed"
)

// voicemeeterDirFromUninstall gets the install folder from the UninstallString value of the
// registry key, for example `"C:\Program Files (x86)\VB\Voicemeeter\VoicemeeterSetup.exe" /x`
func voicemeeterDirFromUninstall(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			s = s[1 : 1+end]
		} else {
			s = s[1:]
		}
	} else if i := strings.LastIndex(strings.ToLower(s), ".exe"); i >= 0 {
		s = s[:i+4]
	}
	// the path is a Windows path on every platform; filepath only works for the host
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		return filepath.FromSlash(strings.ReplaceAll(s[:i], `\`, "/"))
	}
	return ""
}

// voicemeeterRemote is what the rest of deej uses
type voicemeeterRemote interface {
	// SetGain sets Strip[n].Gain or Bus[n].Gain from a slider position (0..1)
	SetGain(t extTarget, v float32)
	// Status says if Voicemeeter can be used, with a short text for the window
	Status() (installed bool, text string)
	Close()
}
