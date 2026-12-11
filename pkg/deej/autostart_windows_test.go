package deej

import "testing"

func TestAutostartValueMatches(t *testing.T) {
	exe := `C:\Apps\deej\deej.exe`
	cases := []struct {
		value string
		want  bool
	}{
		{`"C:\Apps\deej\deej.exe" --autostart`, true},
		{`"C:\Apps\deej\deej.exe"`, true},
		{`"c:\apps\DEEJ\deej.exe" --autostart`, true},
		{`"C:\Other\deej.exe" --autostart`, false},
		{``, false},
	}
	for _, c := range cases {
		if got := autostartValueMatches(c.value, exe); got != c.want {
			t.Errorf("autostartValueMatches(%q) = %v, want %v", c.value, got, c.want)
		}
	}
}

func TestMarkerDecision(t *testing.T) {
	cases := []struct {
		name   string
		stored string
		mtime  int64
		want   bool
	}{
		{"missing file", "", 100, true},
		{"old format", "1", 100, true},
		{"same marker", "100", 100, false},
		{"same marker with newline", "100\n", 100, false},
		{"new install", "100", 200, true},
		{"garbage", "abc", 100, true},
	}
	for _, c := range cases {
		if got := markerDecision(c.stored, c.mtime); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestStartupApprovedEnabled(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{"empty", nil, true},
		{"02", []byte{0x02, 0, 0, 0}, true},
		{"06", []byte{0x06, 0, 0, 0}, true},
		{"03", []byte{0x03, 0, 0, 0}, false},
		{"07", []byte{0x07, 0, 0, 0}, false},
	}
	for _, c := range cases {
		if got := startupApprovedEnabled(c.data); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAutostartRepair(t *testing.T) {
	exe := `C:\New\deej.exe`
	existing := map[string]bool{`C:\Other\deej.exe`: true, exe: true}
	exists := func(p string) bool { return existing[p] }
	cases := []struct {
		name    string
		value   string
		wantNew string
		wantOk  bool
	}{
		{"current with flag", `"C:\New\deej.exe" --autostart`, "", false},
		{"current without flag", `"C:\New\deej.exe"`, autostartValue(exe), true},
		{"missing exe", `"C:\Gone\deej.exe" --autostart`, autostartValue(exe), true},
		{"other exe exists", `"C:\Other\deej.exe" --autostart`, "", false},
		{"unquoted missing", `C:\Gone\deej.exe`, autostartValue(exe), true},
		{"empty", ``, "", false},
	}
	for _, c := range cases {
		got, ok := autostartRepair(c.value, exe, exists)
		if got != c.wantNew || ok != c.wantOk {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", c.name, got, ok, c.wantNew, c.wantOk)
		}
	}
}
