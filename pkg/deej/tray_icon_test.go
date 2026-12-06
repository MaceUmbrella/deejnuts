package deej

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"

	"github.com/omriharel/deej/pkg/deej/icon"
)

func TestGreyIconKeepsSizesAndAlpha(t *testing.T) {
	out, err := greyIcon(icon.DeejLogo)
	if err != nil {
		t.Fatal(err)
	}
	n := int(binary.LittleEndian.Uint16(icon.DeejLogo[4:6]))
	if int(binary.LittleEndian.Uint16(out[4:6])) != n {
		t.Fatal("image count changed")
	}
	for i := 0; i < n; i++ {
		a, b := icon.DeejLogo[6+16*i:6+16*i+16], out[6+16*i:6+16*i+16]
		if !bytes.Equal(a[:8], b[:8]) {
			t.Fatalf("entry %d: size fields changed", i)
		}
		off := int(binary.LittleEndian.Uint32(b[12:16]))
		size := int(binary.LittleEndian.Uint32(b[8:12]))
		data := out[off : off+size]
		if bytes.HasPrefix(data, []byte("\x89PNG")) {
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil || img.Bounds().Dx() != 256 {
				t.Fatalf("entry %d: bad png: %v", i, err)
			}
			continue
		}
		w := int(binary.LittleEndian.Uint32(data[4:8]))
		h := int(binary.LittleEndian.Uint32(data[8:12])) / 2
		px := data[40 : 40+w*h*4]
		for j := 0; j < len(px); j += 4 {
			if px[j] != px[j+1] || px[j+1] != px[j+2] {
				t.Fatalf("entry %d: pixel is not grey", i)
			}
		}
		// alpha is the same as in the original
		offIn := int(binary.LittleEndian.Uint32(a[12:16]))
		orig := icon.DeejLogo[offIn+40 : offIn+40+w*h*4]
		for j := 3; j < len(px); j += 4 {
			if px[j] != orig[j] {
				t.Fatalf("entry %d: alpha changed", i)
			}
		}
	}
}
