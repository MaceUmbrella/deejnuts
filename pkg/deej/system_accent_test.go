package deej

import "testing"

func TestAccentHexFromABGR(t *testing.T) {
	// the registry value is 0xAABBGGRR: this is the blue 0x0078d4 of Windows
	if got := accentHexFromABGR(0xffd47800); got != "#0078d4" {
		t.Errorf("got %q", got)
	}
	if got := accentHexFromABGR(0x00000001); got != "#010000" {
		t.Errorf("got %q", got)
	}
}

func TestAccentSystemSetting(t *testing.T) {
	if a := defaultAppearance(); a.Accent != "system" {
		t.Errorf("a new setup follows Windows: %q", a.Accent)
	}
	if a := appearanceFromMap(map[string]string{"accent": " System "}); a.Accent != "system" {
		t.Errorf("parse: %q", a.Accent)
	}
	if a := appearanceFromMap(map[string]string{"accent": "#E0457B"}); a.Accent != "#e0457b" {
		t.Errorf("a saved color stays: %q", a.Accent)
	}
	if a := appearanceFromMap(map[string]string{"accent": "nonsense"}); a.Accent != "system" {
		t.Errorf("a bad value gives the default: %q", a.Accent)
	}
	if a := (Appearance{Accent: "system"}).normalized(); a.Accent != "system" {
		t.Errorf("normalized: %q", a.Accent)
	}
	r, g, b := Appearance{Accent: "#102030"}.accentRGB()
	if r != 0x10 || g != 0x20 || b != 0x30 {
		t.Errorf("rgb %d %d %d", r, g, b)
	}
	if h := (Appearance{Accent: "system"}).accentHex(); !hexColorPattern.MatchString(h) {
		t.Errorf("system accent is not a color: %q", h)
	}
	if h := (Appearance{Accent: "junk"}).accentHex(); h != fallbackAccent {
		t.Errorf("fallback: %q", h)
	}
	invalidateSystemAccent()
	_ = systemAccentHex()
}
