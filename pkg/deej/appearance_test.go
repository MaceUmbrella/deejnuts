package deej

import "testing"

func TestSplashDelay(t *testing.T) {
	if got := appearanceFromMap(map[string]string{}).SplashDelay; got != 2 {
		t.Errorf("default splash delay = %d, want 2", got)
	}
	cases := map[string]int{"0": 0, "7": 7, "10": 10, "11": 10, "-3": 0, "abc": 2}
	for in, want := range cases {
		if got := appearanceFromMap(map[string]string{"splash_delay": in}).SplashDelay; got != want {
			t.Errorf("splash_delay %q = %d, want %d", in, got, want)
		}
	}
	if got := (Appearance{SplashDelay: 99}).normalized().SplashDelay; got != 10 {
		t.Errorf("normalized splash delay = %d, want 10", got)
	}
}

func TestStartInTrayDefault(t *testing.T) {
	if !defaultEditableConfig().StartInTray {
		t.Error("start_in_tray should default to true")
	}
}
