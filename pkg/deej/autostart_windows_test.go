package deej

import "testing"

func TestAutostartValueMatches(t *testing.T) {
	exe := `C:\Apps\deej.exe`
	if got := autostartValue(exe); got != `"C:\Apps\deej.exe" --autostart` {
		t.Errorf("autostartValue = %s", got)
	}
	for _, v := range []string{`"C:\Apps\deej.exe"`, `"C:\apps\DEEJ.exe" --autostart`, autostartValue(exe)} {
		if !autostartValueMatches(v, exe) {
			t.Errorf("%s should match", v)
		}
	}
	if autostartValueMatches(`"C:\Other\deej.exe" --autostart`, exe) {
		t.Error("other path should not match")
	}
}
