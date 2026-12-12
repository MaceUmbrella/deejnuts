package deej

import (
	"bytes"
	"context"
	"fmt"
	"time"
)

// flashAVR109 programs a Caterina board (Micro, Leonardo, Pro Micro) with the AVR109 protocol
func (e *flashEnv) flashAVR109(ctx context.Context, b flashBoard, port string, plan flashPlan, prog *flashProgress) error {
	before, err := e.list()
	if err != nil {
		return fmt.Errorf("Cannot read the port list: %w", err)
	}

	prog.set("Starting the bootloader", 3)
	if err := e.touch1200(port); err != nil {
		return err
	}
	bootPort, err := e.waitBootloader(ctx, port, before)
	if err != nil {
		return err
	}
	if err := e.sleep(ctx, 400*time.Millisecond); err != nil {
		return err
	}

	var sp flashPort
	for i := 0; i < 10; i++ {
		sp, err = e.open(bootPort, 57600)
		if err == nil {
			break
		}
		if serr := e.sleep(ctx, 300*time.Millisecond); serr != nil {
			return serr
		}
	}
	if err != nil {
		return fmt.Errorf("Cannot open the bootloader port %s: %w", bootPort, err)
	}
	defer sp.Close()
	sp.SetReadTimeout(50 * time.Millisecond)
	io := newFlashIO(ctx, sp, e.ioWait)

	prog.set("Talking to the bootloader", 6)
	var hello []byte
	for i := 0; i < 5; i++ {
		hello, err = io.exchange([]byte{'S'}, 7)
		if err == nil && len(hello) == 7 {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		sp.ResetInputBuffer()
	}
	if err != nil {
		return fmt.Errorf("The bootloader did not answer. Push the reset button two times and try again.")
	}

	// block size
	resp, err := io.exchange([]byte{'b'}, 3)
	if err != nil {
		return err
	}
	blockSize := 128
	if resp[0] == 'Y' {
		if n := int(resp[1])<<8 | int(resp[2]); n > 0 && n <= 256 {
			blockSize = n
		}
	}

	if err := avrExpectCR(io, 'P'); err != nil {
		return fmt.Errorf("The bootloader did not enter program mode: %w", err)
	}

	// signature, sent in reverse order
	sig, err := io.exchange([]byte{'s'}, 3)
	if err != nil {
		return err
	}
	got := [3]byte{sig[2], sig[1], sig[0]}
	if got != b.Signature {
		avrLeave(io)
		return &flashSignatureError{got: got, want: b.Signature}
	}

	if plan.save != nil {
		hi := 20
		if plan.image == nil {
			hi = 92
		}
		prog.set("Reading the board", 9)
		data, err := avrReadApp(io, blockSize, b.FlashBytes, prog, 9, hi)
		if err == nil {
			err = plan.save(data)
		}
		if err != nil {
			avrLeave(io) // start the old program again
			return backupFailure(err)
		}
		if plan.check != nil {
			if err := plan.check(data); err != nil {
				avrLeave(io)
				return err
			}
		}
	}

	if plan.image == nil {
		return e.avrFinish(ctx, io, sp, port, prog)
	}

	prog.set("Erasing the board", 20)
	eraseWait := e.eraseWait
	if eraseWait < io.timeout {
		eraseWait = io.timeout
	}
	r, err := io.exchangeWait([]byte{'e'}, 1, eraseWait)
	if err == nil && r[0] != '\r' {
		err = fmt.Errorf("unexpected answer 0x%02X", r[0])
	}
	if err != nil {
		return fmt.Errorf("Erase failed: %w", err)
	}

	padded := padImage(plan.image, blockSize)
	blocks := len(padded) / blockSize
	for i := 0; i < blocks; i++ {
		prog.set("Writing the program", 22+i*38/blocks)
		if err := avrSetAddr(io, i*blockSize/2); err != nil {
			return err
		}
		cmd := append([]byte{'B', byte(blockSize >> 8), byte(blockSize), 'F'}, padded[i*blockSize:(i+1)*blockSize]...)
		r, err := io.exchange(cmd, 1)
		if err != nil {
			return fmt.Errorf("Write failed: %w", err)
		}
		if r[0] != '\r' {
			return fmt.Errorf("Write failed at block %d", i+1)
		}
	}

	for i := 0; i < blocks; i++ {
		prog.set("Checking the program", 60+i*35/blocks)
		if err := avrSetAddr(io, i*blockSize/2); err != nil {
			return err
		}
		r, err := io.exchange([]byte{'g', byte(blockSize >> 8), byte(blockSize), 'F'}, blockSize)
		if err != nil {
			return fmt.Errorf("Check failed: %w", err)
		}
		if !bytes.Equal(r, padded[i*blockSize:(i+1)*blockSize]) {
			return fmt.Errorf("The program on the board is not correct (block %d). Try again.", i+1)
		}
	}

	return e.avrFinish(ctx, io, sp, port, prog)
}

// avrFinish leaves the bootloader and waits for the board to come back
func (e *flashEnv) avrFinish(ctx context.Context, io *flashIO, sp flashPort, port string, prog *flashProgress) error {
	prog.set("Starting the board program", 96)
	if err := avrLeave(io); err != nil {
		return err
	}
	sp.Close()

	prog.set("Waiting for the board", 98)
	e.waitPort(ctx, port, 10*time.Second) // not an error when it does not return
	return nil
}

// avrReadApp reads the first size bytes of flash: "A" sets the word address, then "g" + block size
// (2 bytes, big endian) + "F" answers that many bytes. progress goes from lo to hi percent
func avrReadApp(io *flashIO, blockSize, size int, prog *flashProgress, lo, hi int) ([]byte, error) {
	blocks := (size + blockSize - 1) / blockSize
	out := make([]byte, 0, blocks*blockSize)
	for i := 0; i < blocks; i++ {
		prog.set("Reading the board", lo+i*(hi-lo)/blocks)
		if err := avrSetAddr(io, i*blockSize/2); err != nil {
			return nil, err
		}
		r, err := io.exchange([]byte{'g', byte(blockSize >> 8), byte(blockSize), 'F'}, blockSize)
		if err != nil {
			return nil, fmt.Errorf("Read failed: %w", err)
		}
		out = append(out, r...)
	}
	return out[:size], nil
}

func avrExpectCR(io *flashIO, cmd byte) error {
	r, err := io.exchange([]byte{cmd}, 1)
	if err != nil {
		return err
	}
	if r[0] != '\r' {
		return fmt.Errorf("unexpected answer 0x%02X", r[0])
	}
	return nil
}

func avrLeave(io *flashIO) error {
	if err := avrExpectCR(io, 'L'); err != nil {
		return err
	}
	return avrExpectCR(io, 'E')
}

// avrSetAddr sets the word address
func avrSetAddr(io *flashIO, word int) error {
	r, err := io.exchange([]byte{'A', byte(word >> 8), byte(word)}, 1)
	if err != nil {
		return err
	}
	if r[0] != '\r' {
		return fmt.Errorf("The board did not accept the address")
	}
	return nil
}

// touch1200 opens the port at 1200 baud with DTR low and closes it. this makes Caterina reset
// into its bootloader
func (e *flashEnv) touch1200(port string) error {
	p, err := e.open(port, 1200)
	if err != nil {
		return fmt.Errorf("Cannot open %s. Close other programs that use this port: %w", port, err)
	}
	p.SetDTR(false)
	p.SetRTS(false)
	return p.Close()
}

// waitBootloader waits for the bootloader port: a new port name, or the same name after it went away
func (e *flashEnv) waitBootloader(ctx context.Context, port string, before []string) (string, error) {
	known := map[string]bool{}
	for _, n := range before {
		known[n] = true
	}
	gone := false
	step := 100 * time.Millisecond
	var names []string
	for waited := time.Duration(0); waited < 8*time.Second; waited += step {
		if err := e.sleep(ctx, step); err != nil {
			return "", err
		}
		var err error
		names, err = e.list()
		if err != nil {
			continue
		}
		present := false
		for _, n := range names {
			if n == port {
				present = true
			} else if !known[n] {
				return n, nil
			}
		}
		if !present {
			gone = true
		} else if gone {
			return port, nil
		}
	}
	for _, n := range names {
		if n == port {
			return port, nil // it may be ready already
		}
	}
	return "", fmt.Errorf("The board did not start its bootloader. Push the reset button two times and try again.")
}

// waitPort waits until a port name is in the list
func (e *flashEnv) waitPort(ctx context.Context, port string, limit time.Duration) bool {
	step := 200 * time.Millisecond
	for waited := time.Duration(0); waited < limit; waited += step {
		if e.sleep(ctx, step) != nil {
			return false
		}
		names, err := e.list()
		if err != nil {
			continue
		}
		for _, n := range names {
			if n == port {
				return true
			}
		}
	}
	return false
}
