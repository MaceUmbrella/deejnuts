package deej

import (
	"bytes"
	"testing"
)

func TestPatchFirmwareLights(t *testing.T) {
	marker := []byte(lightsMarker)
	for _, b := range flashBoards {
		for n := 1; n <= maxFlashSliders; n++ {
			img := embeddedImage(t, b.ID, n)
			if c := bytes.Count(img, marker); c != 1 {
				t.Fatalf("%s-%d: marker found %d times", b.ID, n, c)
			}
			for mode := 0; mode <= 3; mode++ {
				out, err := patchFirmwareLights(img, mode)
				if err != nil {
					t.Fatal(b.ID, n, err)
				}
				at := bytes.Index(out, marker) + len(marker)
				if out[at] != byte('0'+mode) || len(out) != len(img) {
					t.Fatalf("%s-%d mode %d: wrong digit %q", b.ID, n, mode, out[at])
				}
				if mode != 0 && bytes.Equal(out, img) {
					t.Fatalf("%s-%d: image not changed", b.ID, n)
				}
			}
		}
	}
	if _, err := patchFirmwareLights([]byte("none"), 1); err == nil {
		t.Error("image without marker must fail")
	}
	if _, err := patchFirmwareLights([]byte("DEEJLIGHTS=0"), 4); err == nil {
		t.Error("mode 4 must fail")
	}
	for in, want := range map[string]int{"": 0, "normal": 0, "off": 1, "modes": 2, "activity": 3, "x": 0} {
		if got := lightModeDigit(in); got != want {
			t.Errorf("lightModeDigit(%q) = %d, want %d", in, got, want)
		}
	}
}
