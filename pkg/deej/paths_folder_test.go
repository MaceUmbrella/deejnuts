package deej

import "testing"

// an installed deej never takes a config.yaml from the folder it was started in (a terminal in
// the source folder once made the installed deej use the sample config)
func TestUseCurrentFolder(t *testing.T) {
	cases := []struct {
		installed, hasConfig, want bool
	}{
		{installed: true, hasConfig: true, want: false},
		{installed: true, hasConfig: false, want: false},
		{installed: false, hasConfig: true, want: true},
		{installed: false, hasConfig: false, want: false},
	}
	for _, c := range cases {
		if got := useCurrentFolder(c.installed, c.hasConfig); got != c.want {
			t.Errorf("useCurrentFolder(installed=%v, hasConfig=%v) = %v, want %v", c.installed, c.hasConfig, got, c.want)
		}
	}
}
