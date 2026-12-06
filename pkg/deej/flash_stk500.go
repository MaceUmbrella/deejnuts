package deej

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	stkPage = 128
	stkOK   = 0x14
	stkIn   = 0x10
	stkEOP  = 0x20
)

// flashSTK500 programs an Uno or Nano (Optiboot, STK500v1). it tries each speed of the board
func (e *flashEnv) flashSTK500(ctx context.Context, b flashBoard, port string, image []byte, prog *flashProgress) error {
	var last error
	for _, baud := range b.Bauds {
		err := e.stkAttempt(ctx, b, port, baud, image, prog)
		if err == nil {
			return nil
		}
		if !errors.Is(err, errNoSync) {
			return err
		}
		last = err
	}
	return fmt.Errorf("The board did not answer. Make sure you chose the right board and port, then try again: %w", last)
}

func (e *flashEnv) stkAttempt(ctx context.Context, b flashBoard, port string, baud int, image []byte, prog *flashProgress) error {
	prog.set("Resetting the board", 3)
	p, err := e.open(port, baud)
	if err != nil {
		return fmt.Errorf("Cannot open %s. Close other programs that use this port: %w", port, err)
	}
	defer p.Close()
	p.SetReadTimeout(50 * time.Millisecond)
	io := newFlashIO(ctx, p, e.ioWait)

	// reset with DTR/RTS like avrdude
	p.SetDTR(false)
	p.SetRTS(false)
	if err := e.sleep(ctx, 250*time.Millisecond); err != nil {
		return err
	}
	p.SetDTR(true)
	p.SetRTS(true)
	if err := e.sleep(ctx, 50*time.Millisecond); err != nil {
		return err
	}
	p.ResetInputBuffer()

	prog.set("Talking to the bootloader", 6)
	synced := false
	for i := 0; i < 10 && !synced; i++ {
		r, err := io.exchange([]byte{0x30, stkEOP}, 2)
		if err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && r[0] == stkOK && r[1] == stkIn {
			synced = true
			break
		}
		p.ResetInputBuffer()
		if err := e.sleep(ctx, 50*time.Millisecond); err != nil {
			return err
		}
	}
	if !synced {
		return errNoSync
	}

	if err := stkCmd(io, []byte{0x50, stkEOP}, 0); err != nil {
		return fmt.Errorf("The bootloader did not enter program mode: %w", err)
	}

	sig, err := stkRead(io, []byte{0x75, stkEOP}, 3)
	if err != nil {
		return err
	}
	got := [3]byte{sig[0], sig[1], sig[2]}
	if got != b.Signature {
		stkCmd(io, []byte{0x51, stkEOP}, 0)
		return &flashSignatureError{got: got, want: b.Signature}
	}

	padded := padImage(image, stkPage)
	pages := len(padded) / stkPage
	for i := 0; i < pages; i++ {
		prog.set("Writing the program", 10+i*50/pages)
		if err := stkLoadAddr(io, i*stkPage/2); err != nil {
			return err
		}
		cmd := append([]byte{0x64, 0, stkPage, 'F'}, padded[i*stkPage:(i+1)*stkPage]...)
		cmd = append(cmd, stkEOP)
		if err := stkCmd(io, cmd, 0); err != nil {
			return fmt.Errorf("Write failed at page %d: %w", i+1, err)
		}
	}
	for i := 0; i < pages; i++ {
		prog.set("Checking the program", 60+i*35/pages)
		if err := stkLoadAddr(io, i*stkPage/2); err != nil {
			return err
		}
		r, err := stkRead(io, []byte{0x74, 0, stkPage, 'F', stkEOP}, stkPage)
		if err != nil {
			return fmt.Errorf("Check failed: %w", err)
		}
		if !bytes.Equal(r, padded[i*stkPage:(i+1)*stkPage]) {
			return fmt.Errorf("The program on the board is not correct (page %d). Try again.", i+1)
		}
	}

	prog.set("Starting the new program", 97)
	if err := stkCmd(io, []byte{0x51, stkEOP}, 0); err != nil {
		return err
	}
	return e.sleep(ctx, 500*time.Millisecond)
}

func stkLoadAddr(io *flashIO, word int) error {
	return stkCmd(io, []byte{0x55, byte(word), byte(word >> 8), stkEOP}, 0)
}

// stkCmd sends a command and expects 0x14 0x10
func stkCmd(io *flashIO, cmd []byte, _ int) error {
	r, err := io.exchange(cmd, 2)
	if err != nil {
		return err
	}
	if r[0] != stkOK || r[1] != stkIn {
		return fmt.Errorf("unexpected answer %02X %02X", r[0], r[1])
	}
	return nil
}

// stkRead sends a command and expects 0x14, n bytes, 0x10
func stkRead(io *flashIO, cmd []byte, n int) ([]byte, error) {
	r, err := io.exchange(cmd, n+2)
	if err != nil {
		return nil, err
	}
	if r[0] != stkOK || r[n+1] != stkIn {
		return nil, fmt.Errorf("unexpected answer")
	}
	return r[1 : n+1], nil
}
