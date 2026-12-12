package deej

import "testing"

func TestOverlayLookSpecTable(t *testing.T) {
	for _, name := range []string{overlayLookDeej, overlayLookMac, overlayLookWindows, overlayLookLinux} {
		l, ok := overlayLooks[name]
		if !ok {
			t.Fatalf("no spec for look %q", name)
		}
		if l.corner <= 0 || l.alpha == 0 || l.minW <= 0 || l.padX <= 0 || l.padY <= 0 || l.rowH < l.titleTop+48 || l.titleH <= 0 ||
			l.titleSize <= 0 || l.titleWeight <= 0 || l.barH <= 0 || l.colBarW <= 0 || l.barTop+l.barH > l.rowH {
			t.Errorf("look %q has a missing or impossible value: %+v", name, *l)
		}
		if l.showPct && (l.pctSize <= 0 || l.pctWeight <= 0) || l.showIcon && l.iconSize <= 0 {
			t.Errorf("look %q: percent or icon without a size", name)
		}
		if !l.themed {
			for i, p := range l.pal {
				if p.background == 0 || p.text == 0 || p.track == 0 || p.fill == 0 {
					t.Errorf("look %q palette %d is incomplete", name, i)
				}
			}
		}
		for _, theme := range []string{"light", "dark", "midnight"} {
			c := overlayStyle{Look: name, Theme: theme, Accent: [3]byte{1, 2, 3}}.colors()
			if c.fill == lookAccent {
				t.Errorf("look %q (%s): fill is not resolved", name, theme)
			}
		}
	}
	if lookSpec("bogus") != overlayLooks[overlayLookDeej] {
		t.Error("an unknown look must give the deej look")
	}
}

func TestSpeakerGlyph(t *testing.T) {
	for v, want := range map[float32]string{0: "", 0.2: "", 0.5: "", 1: ""} {
		if got := speakerGlyph(v); got != want {
			t.Errorf("speakerGlyph(%v) = %U", v, []rune(got)[0])
		}
	}
}
