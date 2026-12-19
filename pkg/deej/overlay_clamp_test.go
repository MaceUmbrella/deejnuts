package deej

import "testing"

func TestOverlayClamps(t *testing.T) {
	if clampOverlaySize(10) != 70 || clampOverlaySize(500) != 150 || clampOverlaySize(100) != 100 {
		t.Fatal("size clamp")
	}
	if clampOverlayOpacity(0) != 50 || clampOverlayOpacity(300) != 100 || clampOverlayOpacity(80) != 80 {
		t.Fatal("opacity clamp")
	}
	if clampOverlaySeconds(0) != 0.5 || clampOverlaySeconds(99) != 5 || clampOverlaySeconds(1.44) != 1.4 {
		t.Fatal("seconds clamp")
	}
	// an old config has none of the keys: the look stays as before
	a := automationsFromMap(map[string]string{})
	if a.OverlaySize != 100 || a.OverlayOpacity != 100 || a.OverlaySeconds != 1.4 {
		t.Fatalf("defaults changed: %+v", a)
	}
}
