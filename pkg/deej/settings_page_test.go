package deej

import "testing"

func TestSettingsPageNames(t *testing.T) {
	for page, ok := range map[string]bool{
		"connection": true, "sliders": true, "": false, "Board": false,
		"a\")+alert(1)//": false, "x#y": false, "page-2": false,
	} {
		if validSettingsPage(page) != ok {
			t.Errorf("validSettingsPage(%q) = %v, want %v", page, !ok, ok)
		}
	}
	if got := settingsPageFromURL("http://127.0.0.1:1/?token=t#connection"); got != "connection" {
		t.Errorf("page from url = %q", got)
	}
	if got := settingsPageFromURL("http://127.0.0.1:1/?token=t"); got != "" {
		t.Errorf("page from url without # = %q", got)
	}
	if got := settingsPageFromURL("http://x/#a');evil()"); got != "" {
		t.Errorf("bad page from url = %q", got)
	}
}
