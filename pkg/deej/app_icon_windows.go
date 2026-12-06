package deej

import (
	"bytes"
	"image"
	"image/png"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var procPrivateExtractIcons = windows.NewLazySystemDLL("user32.dll").NewProc("PrivateExtractIconsW")

// exeIconPNG reads the main icon of an .exe at the given size (px) and encodes it as PNG
func exeIconPNG(path string, size int) ([]byte, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false
	}

	var icon win.HICON
	var iconID uint32
	n, _, _ := procPrivateExtractIcons.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(size), uintptr(size),
		uintptr(unsafe.Pointer(&icon)), uintptr(unsafe.Pointer(&iconID)), 1, 0)
	if n == 0 || n == 0xFFFFFFFF || icon == 0 {
		return nil, false
	}
	defer win.DestroyIcon(icon)

	img, ok := iconToImage(icon)
	if !ok {
		return nil, false
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

func iconToImage(icon win.HICON) (*image.NRGBA, bool) {
	var info win.ICONINFO
	if !win.GetIconInfo(icon, &info) {
		return nil, false
	}
	defer win.DeleteObject(win.HGDIOBJ(info.HbmMask))
	if info.HbmColor == 0 {
		return nil, false // monochrome icons: not worth showing
	}
	defer win.DeleteObject(win.HGDIOBJ(info.HbmColor))

	var bm win.BITMAP
	if win.GetObject(win.HGDIOBJ(info.HbmColor), unsafe.Sizeof(bm), unsafe.Pointer(&bm)) == 0 {
		return nil, false
	}
	w, h := int(bm.BmWidth), int(bm.BmHeight)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return nil, false
	}

	dc := win.GetDC(0)
	defer win.ReleaseDC(0, dc)

	readBits := func(bmp win.HBITMAP) ([]byte, bool) {
		var bi win.BITMAPINFO
		bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
		bi.BmiHeader.BiWidth = int32(w)
		bi.BmiHeader.BiHeight = -int32(h) // top-down
		bi.BmiHeader.BiPlanes = 1
		bi.BmiHeader.BiBitCount = 32
		bi.BmiHeader.BiCompression = win.BI_RGB
		bits := make([]byte, w*h*4)
		if win.GetDIBits(dc, bmp, 0, uint32(h), &bits[0], &bi, win.DIB_RGB_COLORS) == 0 {
			return nil, false
		}
		return bits, true
	}

	color, ok := readBits(info.HbmColor)
	if !ok {
		return nil, false
	}

	hasAlpha := false
	for i := 3; i < len(color); i += 4 {
		if color[i] != 0 {
			hasAlpha = true
			break
		}
	}
	var mask []byte
	if !hasAlpha {
		if mask, ok = readBits(info.HbmMask); !ok {
			return nil, false
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		b, g, r, a := color[i*4], color[i*4+1], color[i*4+2], color[i*4+3]
		if !hasAlpha {
			a = 255
			if mask[i*4] != 0 { // mask white = transparent
				a = 0
			}
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = r, g, b, a
	}
	return img, true
}
