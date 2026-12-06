package deej

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// hexLine builds one Intel HEX record
func hexLine(typ byte, addr int, data ...byte) string {
	b := append([]byte{byte(len(data)), byte(addr >> 8), byte(addr), typ}, data...)
	var sum byte
	for _, x := range b {
		sum += x
	}
	b = append(b, -sum)
	return fmt.Sprintf(":%X\r\n", b)
}

func testHex(image []byte) []byte {
	var sb strings.Builder
	for i := 0; i < len(image); i += 16 {
		end := i + 16
		if end > len(image) {
			end = len(image)
		}
		sb.WriteString(hexLine(0, i, image[i:end]...))
	}
	sb.WriteString(hexLine(1, 0))
	return []byte(sb.String())
}

func testImage(n int) []byte {
	img := make([]byte, n)
	for i := range img {
		img[i] = byte(i*7 + 1)
	}
	return img
}

func TestParseIntelHex(t *testing.T) {
	img := testImage(300)
	got, err := parseIntelHex(testHex(img))
	if err != nil || !bytes.Equal(got, img) {
		t.Fatalf("round trip failed: %v", err)
	}

	// gap is filled with 0xFF
	h := hexLine(0, 0, 1, 2) + hexLine(0, 6, 9) + hexLine(1, 0)
	got, err = parseIntelHex([]byte(h))
	if err != nil || !bytes.Equal(got, []byte{1, 2, 0xFF, 0xFF, 0xFF, 0xFF, 9}) {
		t.Fatalf("gap fill: %v %v", got, err)
	}

	// extended linear address
	h = hexLine(4, 0, 0, 1) + hexLine(0, 0, 5) + hexLine(1, 0)
	if _, err = parseIntelHex([]byte(h)); err != nil {
		t.Fatalf("extended: %v", err)
	}

	bad := strings.Replace(h, "05", "06", 1)
	for name, in := range map[string]string{
		"checksum": strings.Replace(hexLine(0, 0, 1, 2)+hexLine(1, 0), ":02000000010", ":02000000020", 1),
		"no eof":   hexLine(0, 0, 1),
		"garbage":  "hello\r\n",
		"empty":    hexLine(1, 0),
		"bad hex":  ":0Z\r\n",
	} {
		if _, err := parseIntelHex([]byte(in)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	_ = bad
}

// ---------- fake board ----------

type fakeBoard struct {
	mu        sync.Mutex
	protocol  string
	sig       [3]byte
	flash     []byte
	addr      int // word address
	in        []byte
	out       []byte
	rejectAll bool // never answers
	left      bool
	onLeave   func()
	dtr       []bool
}

func newFakeBoard(protocol string, sig [3]byte) *fakeBoard {
	return &fakeBoard{protocol: protocol, sig: sig, flash: bytes.Repeat([]byte{0xFF}, 32768)}
}

func (f *fakeBoard) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := copy(p, f.out)
	f.out = f.out[n:]
	return n, nil
}
func (f *fakeBoard) Close() error                       { return nil }
func (f *fakeBoard) SetReadTimeout(time.Duration) error { return nil }
func (f *fakeBoard) SetRTS(bool) error                  { return nil }
func (f *fakeBoard) ResetInputBuffer() error            { f.mu.Lock(); f.out = nil; f.mu.Unlock(); return nil }
func (f *fakeBoard) SetDTR(v bool) error                { f.dtr = append(f.dtr, v); return nil }

func (f *fakeBoard) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rejectAll {
		return len(p), nil
	}
	f.in = append(f.in, p...)
	for f.step() {
	}
	return len(p), nil
}

func (f *fakeBoard) reply(b ...byte) { f.out = append(f.out, b...) }

// step handles one complete command in f.in, if there is one
func (f *fakeBoard) step() bool {
	b := f.in
	if len(b) == 0 {
		return false
	}
	take := func(n int) { f.in = f.in[n:] }
	if f.protocol == "avr109" {
		switch b[0] {
		case 'S':
			f.reply([]byte("CATERIN")...)
		case 'b':
			f.reply('Y', 0, 128)
		case 'P', 'e', 'L', 'E':
			f.reply('\r')
			if b[0] == 'E' {
				f.left = true
				if f.onLeave != nil {
					f.onLeave()
				}
			}
		case 's':
			f.reply(f.sig[2], f.sig[1], f.sig[0])
		case 'A':
			if len(b) < 3 {
				return false
			}
			f.addr = int(b[1])<<8 | int(b[2])
			f.reply('\r')
			take(3)
			return true
		case 'B':
			if len(b) < 4 {
				return false
			}
			n := int(b[1])<<8 | int(b[2])
			if len(b) < 4+n {
				return false
			}
			copy(f.flash[f.addr*2:], b[4:4+n])
			f.addr += n / 2
			f.reply('\r')
			take(4 + n)
			return true
		case 'g':
			if len(b) < 4 {
				return false
			}
			n := int(b[1])<<8 | int(b[2])
			f.reply(f.flash[f.addr*2 : f.addr*2+n]...)
			f.addr += n / 2
			take(4)
			return true
		default:
			f.reply('?')
		}
		take(1)
		return true
	}

	// stk500
	switch b[0] {
	case 0x30, 0x50, 0x51:
		if len(b) < 2 {
			return false
		}
		f.reply(0x14, 0x10)
		take(2)
	case 0x75:
		if len(b) < 2 {
			return false
		}
		f.reply(0x14, f.sig[0], f.sig[1], f.sig[2], 0x10)
		take(2)
	case 0x55:
		if len(b) < 4 {
			return false
		}
		f.addr = int(b[2])<<8 | int(b[1])
		f.reply(0x14, 0x10)
		take(4)
	case 0x64:
		if len(b) < 4 {
			return false
		}
		n := int(b[1])<<8 | int(b[2])
		if len(b) < 5+n {
			return false
		}
		copy(f.flash[f.addr*2:], b[4:4+n])
		f.reply(0x14, 0x10)
		take(5 + n)
	case 0x74:
		if len(b) < 5 {
			return false
		}
		n := int(b[1])<<8 | int(b[2])
		f.reply(0x14)
		f.reply(f.flash[f.addr*2 : f.addr*2+n]...)
		f.reply(0x10)
		take(5)
	default:
		take(1)
	}
	return true
}

type fakeEnvOpts struct {
	board *fakeBoard
	// stk500: baud the board answers at (0 = any)
	answerBaud int
}

func newTestEnv(t *testing.T, image []byte, o fakeEnvOpts) (*flashEnv, *[]int) {
	var mu sync.Mutex
	touched := false
	bauds := []int{}
	silent := newFakeBoard(o.board.protocol, o.board.sig)
	silent.rejectAll = true
	env := &flashEnv{
		ioWait: 20 * time.Millisecond,
		scale:  1000,
		firmware: func(board string, n int) ([]byte, error) {
			return testHex(image), nil
		},
	}
	o.board.onLeave = func() { mu.Lock(); touched = false; mu.Unlock() }
	env.list = func() ([]string, error) {
		mu.Lock()
		defer mu.Unlock()
		if o.board.protocol == "avr109" && touched {
			return []string{"COM9"}, nil
		}
		return []string{"COM3"}, nil
	}
	env.open = func(name string, baud int) (flashPort, error) {
		mu.Lock()
		defer mu.Unlock()
		bauds = append(bauds, baud)
		if o.board.protocol == "avr109" {
			if baud == 1200 {
				touched = true
				return newFakeBoard("avr109", o.board.sig), nil
			}
			if name != "COM9" {
				return nil, errors.New("no such port")
			}
			return o.board, nil
		}
		if o.answerBaud != 0 && baud != o.answerBaud {
			return silent, nil
		}
		return o.board, nil
	}
	return env, &bauds
}

func runFlashTest(t *testing.T, env *flashEnv, board string) (*flashProgress, error) {
	t.Helper()
	req := flashRequest{Port: "COM3", Board: board, Sliders: 5}
	b, img, err := env.prepare(req)
	if err != nil {
		return nil, err
	}
	prog := newFlashProgress()
	prog.begin(req)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = env.flash(ctx, b, req.Port, img, prog)
	prog.finish(err)
	return prog, err
}

func TestFlashAVR109(t *testing.T) {
	image := testImage(1000)
	fb := newFakeBoard("avr109", sigATmega32u4)
	env, bauds := newTestEnv(t, image, fakeEnvOpts{board: fb})
	prog, err := runFlashTest(t, env, "micro")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fb.flash[:len(image)], image) {
		t.Fatal("flash content differs")
	}
	if fb.flash[len(image)+300] != 0xFF {
		t.Fatal("flash after the image changed")
	}
	if !fb.left {
		t.Fatal("did not leave the bootloader")
	}
	if (*bauds)[0] != 1200 {
		t.Fatalf("no 1200 baud touch: %v", *bauds)
	}
	if st := prog.snapshot(); st.State != flashDone || st.Percent != 100 {
		t.Fatalf("bad status %+v", st)
	}
}

func TestFlashSTK500(t *testing.T) {
	image := testImage(700)
	fb := newFakeBoard("stk500", sigATmega328P)
	env, _ := newTestEnv(t, image, fakeEnvOpts{board: fb})
	if _, err := runFlashTest(t, env, "uno"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fb.flash[:len(image)], image) {
		t.Fatal("flash content differs")
	}
	if len(fb.dtr) < 2 || fb.dtr[0] == fb.dtr[1] {
		t.Fatalf("DTR was not toggled: %v", fb.dtr)
	}
}

func TestFlashNanoFallsBackToOldBootloader(t *testing.T) {
	image := testImage(300)
	fb := newFakeBoard("stk500", sigATmega328P)
	env, bauds := newTestEnv(t, image, fakeEnvOpts{board: fb, answerBaud: 57600})
	if _, err := runFlashTest(t, env, "nano"); err != nil {
		t.Fatal(err)
	}
	if len(*bauds) != 2 || (*bauds)[0] != 115200 || (*bauds)[1] != 57600 {
		t.Fatalf("bauds %v", *bauds)
	}
	if !bytes.Equal(fb.flash[:len(image)], image) {
		t.Fatal("flash content differs")
	}
}

func TestFlashSignatureMismatch(t *testing.T) {
	image := testImage(300)
	for _, c := range []struct {
		proto, board string
		sig          [3]byte
		want         [3]byte
	}{
		{"stk500", "uno", sigATmega32u4, sigATmega328P},
		{"avr109", "leonardo", sigATmega328P, sigATmega32u4},
	} {
		fb := newFakeBoard(c.proto, c.sig)
		env, _ := newTestEnv(t, image, fakeEnvOpts{board: fb})
		prog, err := runFlashTest(t, env, c.board)
		var se *flashSignatureError
		if !errors.As(err, &se) {
			t.Fatalf("%s: expected signature error, got %v", c.board, err)
		}
		if !bytes.Equal(fb.flash[:300], bytes.Repeat([]byte{0xFF}, 300)) {
			t.Fatalf("%s: wrote to a wrong chip", c.board)
		}
		if st := prog.snapshot(); st.State != flashError || st.Error == "" {
			t.Fatalf("bad status %+v", st)
		}
	}
}

func TestFlashNoAnswer(t *testing.T) {
	fb := newFakeBoard("stk500", sigATmega328P)
	fb.rejectAll = true
	env, _ := newTestEnv(t, testImage(100), fakeEnvOpts{board: fb})
	if _, err := runFlashTest(t, env, "uno"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestFlashCancel(t *testing.T) {
	fb := newFakeBoard("stk500", sigATmega328P)
	env, _ := newTestEnv(t, testImage(300), fakeEnvOpts{board: fb})
	b, img, _ := env.prepare(flashRequest{Port: "COM3", Board: "uno", Sliders: 5})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	prog := newFlashProgress()
	err := env.flash(ctx, b, "COM3", img, prog)
	prog.finish(err)
	if st := prog.snapshot(); st.State != flashCancelled {
		t.Fatalf("expected cancelled, got %+v (%v)", st, err)
	}
}

func TestMissingFirmware(t *testing.T) {
	_, err := loadFirmwareFrom(fstest.MapFS{}, "uno", 3)
	if !errors.Is(err, errNoFirmware) || err.Error() != "No firmware for this board yet" {
		t.Fatalf("got %v", err)
	}
	env := defaultFlashEnv()
	env.firmware = func(b string, n int) ([]byte, error) { return loadFirmwareFrom(fstest.MapFS{}, b, n) }
	if _, _, err := env.prepare(flashRequest{Port: "COM3", Board: "uno", Sliders: 3}); !errors.Is(err, errNoFirmware) {
		t.Fatalf("prepare: %v", err)
	}
	if _, _, err := env.prepare(flashRequest{Port: "COM3", Board: "uno", Sliders: 9}); err == nil {
		t.Fatal("expected slider count error")
	}
}

func TestGuessFlashBoard(t *testing.T) {
	for _, c := range [][3]string{{"2341", "8037", "micro"}, {"2341", "8036", "leonardo"}, {"2341", "0043", "uno"}, {"1a86", "7523", "nano"}, {"1234", "0001", ""}} {
		if g := guessFlashBoard(c[0], c[1]); g != c[2] {
			t.Errorf("%s:%s = %q, want %q", c[0], c[1], g, c[2])
		}
	}
}
