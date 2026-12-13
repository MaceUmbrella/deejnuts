package deej

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"sync"
	"time"

	"github.com/getlantern/systray"

	"github.com/omriharel/deej/pkg/deej/icon"
)

const (
	trayTooltipOn      = "deej nuts"
	trayTooltipOff     = "deej nuts: no board connected"
	trayTooltipPaused  = "deej nuts: paused"
	trayTooltipNoBoard = "deej nuts (no board)"
)

// greyIcon returns a copy of an ICO file with every pixel turned grey (alpha kept) and a bit less
// contrast, so the tray icon looks "off". entries can be 32-bit BGRA DIBs or PNGs, sizes are kept
func greyIcon(ico []byte) ([]byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return nil, fmt.Errorf("not an ico file")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if len(ico) < 6+16*count {
		return nil, fmt.Errorf("ico directory is cut off")
	}

	entries := make([][]byte, count)
	for i := 0; i < count; i++ {
		e := ico[6+16*i : 6+16*(i+1)]
		size := int(binary.LittleEndian.Uint32(e[8:12]))
		offset := int(binary.LittleEndian.Uint32(e[12:16]))
		if offset < 0 || size < 0 || offset+size > len(ico) {
			return nil, fmt.Errorf("ico entry %d is cut off", i)
		}
		data := append([]byte(nil), ico[offset:offset+size]...)

		var err error
		if bytes.HasPrefix(data, []byte("\x89PNG")) {
			data, err = greyPNG(data)
		} else {
			err = greyDIB(data)
		}
		if err != nil {
			return nil, fmt.Errorf("ico entry %d: %w", i, err)
		}
		entries[i] = data
	}

	out := make([]byte, 6+16*count)
	copy(out, ico[:6])
	for i, data := range entries {
		e := out[6+16*i : 6+16*(i+1)]
		copy(e, ico[6+16*i:6+16*i+8]) // width, height, colors, planes, bit count
		binary.LittleEndian.PutUint32(e[8:12], uint32(len(data)))
		binary.LittleEndian.PutUint32(e[12:16], uint32(len(out)))
		out = append(out, data...)
	}
	return out, nil
}

// greyLevel is the grey for a color: luminance, squeezed toward the middle
func greyLevel(r, g, b float64) uint8 {
	y := 0.299*r + 0.587*g + 0.114*b
	return uint8(0.75*y + 32)
}

// greyDIB greys a 32-bit BGRA bitmap in place (the pixels follow the 40-byte header)
func greyDIB(data []byte) error {
	if len(data) < 40 || binary.LittleEndian.Uint32(data[0:4]) != 40 {
		return fmt.Errorf("unknown bitmap header")
	}
	w := int(int32(binary.LittleEndian.Uint32(data[4:8])))
	h := int(int32(binary.LittleEndian.Uint32(data[8:12]))) / 2 // the height counts the mask too
	if binary.LittleEndian.Uint16(data[14:16]) != 32 || w <= 0 || h <= 0 || len(data) < 40+w*h*4 {
		return fmt.Errorf("only 32-bit bitmaps work")
	}
	px := data[40 : 40+w*h*4]
	for i := 0; i < len(px); i += 4 {
		g := greyLevel(float64(px[i+2]), float64(px[i+1]), float64(px[i]))
		px[i], px[i+1], px[i+2] = g, g, g
	}
	return nil
}

func greyPNG(data []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	dst := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			g := greyLevel(float64(c.R), float64(c.G), float64(c.B))
			dst.SetNRGBA(x, y, color.NRGBA{R: g, G: g, B: g, A: c.A})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// watchTrayIcon shows a grey tray icon while no board is connected. it changes the icon when the
// serial connection reports a change (connect, disconnect, pause, resume), and only touches the
// icon when the state changes. a paused deej closes the port on purpose, so it keeps the normal icon
func (d *Deej) watchTrayIcon() {
	if runtime.GOOS != "windows" {
		return
	}
	grey, err := greyIcon(icon.DeejLogo)
	if err != nil {
		d.logger.Warnw("Failed to make the grey tray icon", "error", err)
		return
	}
	if d.serial == nil {
		return
	}

	var lock sync.Mutex
	off := false
	pausedShown := false
	noBoardShown := false
	update := func() {
		status := d.serial.Status()
		now := !status.Connected && !status.Paused && !status.NoBoard
		paused := d.paused.Load()

		lock.Lock()
		defer lock.Unlock()
		if now == off && paused == pausedShown && status.NoBoard == noBoardShown {
			return
		}
		iconChanged := now != off
		off = now
		pausedShown = paused
		noBoardShown = status.NoBoard
		if iconChanged {
			if off {
				systray.SetIcon(grey)
			} else {
				systray.SetIcon(icon.DeejLogo)
			}
		}
		// the pause state shows in the tooltip only: the icon keeps the board rule
		switch {
		case paused:
			systray.SetTooltip(trayTooltipPaused)
		case status.NoBoard:
			systray.SetTooltip(trayTooltipNoBoard)
		case off:
			systray.SetTooltip(trayTooltipOff)
		default:
			systray.SetTooltip(trayTooltipOn)
		}
	}

	// the pause hotkey and the menu change the pause state without a serial change
	previous := d.onPauseChanged
	d.onPauseChanged = func(paused bool) {
		if previous != nil {
			previous(paused)
		}
		update()
	}

	d.serial.setConnectionChangeHandler(update)

	// the first connection attempt gets a moment before the icon turns grey
	time.AfterFunc(time.Second, update)
}
