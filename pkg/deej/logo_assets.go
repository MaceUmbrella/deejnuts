package deej

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"github.com/omriharel/deej/pkg/deej/icon"
)

// logoPNG returns the biggest PNG picture in an ICO file (deej's logo has one at 256 px), or nil
func logoPNG(ico []byte) []byte {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return nil
	}
	var best []byte
	best = nil
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	for i := 0; i < count && len(ico) >= 6+16*(i+1); i++ {
		e := ico[6+16*i : 6+16*(i+1)]
		size := int(binary.LittleEndian.Uint32(e[8:12]))
		offset := int(binary.LittleEndian.Uint32(e[12:16]))
		if offset < 0 || size < 0 || offset+size > len(ico) {
			continue
		}
		data := ico[offset : offset+size]
		if bytes.HasPrefix(data, []byte("\x89PNG")) && len(data) > len(best) {
			best = data
		}
	}
	return best
}

// logoImage decodes the logo, as NRGBA
func logoImage() image.Image {
	data := logoPNG(icon.DeejLogo)
	if data == nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// notificationIconPath writes the current logo to the temp folder and returns its path. the file
// name holds a hash of the logo, so a new logo in a new version never shows the old file. toasts
// use the 256 px picture: the old .ico copy came out blurry and could be an older logo
func notificationIconPath() (string, error) {
	data, ext := logoPNG(icon.DeejLogo), "png"
	if data == nil {
		data, ext = icon.DeejLogo, "ico"
	}
	sum := sha256.Sum256(data)
	path := filepath.Join(os.TempDir(), fmt.Sprintf("deej-logo-%x.%s", sum[:4], ext))
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		return path, nil
	}
	return path, os.WriteFile(path, data, 0o644)
}
