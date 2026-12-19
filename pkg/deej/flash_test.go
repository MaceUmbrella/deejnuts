package deej

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	erases    int
	writes    int
	// eraseDelay holds back the answer to 'e' (a real Caterina erase takes about 1.9 s)
	eraseDelay time.Duration
	holdUntil  time.Time
}

func newFakeBoard(protocol string, sig [3]byte) *fakeBoard {
	return &fakeBoard{protocol: protocol, sig: sig, flash: bytes.Repeat([]byte{0xFF}, 32768)}
}

func (f *fakeBoard) Read(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Now().Before(f.holdUntil) {
		return 0, nil
	}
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
			if b[0] == 'e' {
				f.erases++
				f.holdUntil = time.Now().Add(f.eraseDelay)
			}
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
			f.writes++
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
		if b[0] == 0x51 {
			f.left = true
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
		f.writes++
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
		ioWait:    20 * time.Millisecond,
		eraseWait: 500 * time.Millisecond,
		scale:     1000,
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

// a real Caterina answers the chip erase after about 1.9 s, longer than the normal answer wait
func TestFlashAVR109SlowErase(t *testing.T) {
	image := testImage(1000)
	fb := newFakeBoard("avr109", sigATmega32u4)
	env, _ := newTestEnv(t, image, fakeEnvOpts{board: fb})
	fb.eraseDelay = 3 * env.ioWait
	if _, err := runFlashTest(t, env, "micro"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fb.flash[:len(image)], image) {
		t.Fatal("flash content differs")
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

func TestIsBootloaderPort(t *testing.T) {
	for _, c := range []struct {
		vid, pid string
		want     bool
	}{{"2341", "0037", true}, {"2a03", "0036", true}, {"2341", "8037", false}, {"1a86", "7523", false}} {
		if g := isBootloaderPort(c.vid, c.pid); g != c.want {
			t.Errorf("%s:%s = %v, want %v", c.vid, c.pid, g, c.want)
		}
	}
}

// ---------- backup and restore ----------

func runPlanTest(t *testing.T, env *flashEnv, board string, plan flashPlan) error {
	t.Helper()
	b, _ := findFlashBoard(board)
	prog := newFlashProgress()
	prog.begin(flashRequest{Port: "COM3", Board: board})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := env.run(ctx, b, "COM3", plan, prog)
	prog.finish(err)
	return err
}

func TestBackupReadAVR109(t *testing.T) {
	image := testImage(1000)
	fb := newFakeBoard("avr109", sigATmega32u4)
	copy(fb.flash, image)
	env, _ := newTestEnv(t, nil, fakeEnvOpts{board: fb})
	var got []byte
	err := runPlanTest(t, env, "micro", flashPlan{save: func(d []byte) error { got = d; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 28672 || !bytes.Equal(got[:1000], image) {
		t.Fatalf("bad read: %d bytes", len(got))
	}
	want := append(append([]byte(nil), image...), bytes.Repeat([]byte{0xFF}, 8)...)
	if !bytes.Equal(trimImage(got), want) {
		t.Fatal("trimmed backup differs from the image")
	}
	if fb.erases != 0 || fb.writes != 0 || !fb.left {
		t.Fatalf("backup only must not write: erases %d writes %d left %v", fb.erases, fb.writes, fb.left)
	}
}

func TestBackupReadSTK500(t *testing.T) {
	for board, size := range map[string]int{"uno": 32256, "nano": 30720} {
		image := testImage(700)
		fb := newFakeBoard("stk500", sigATmega328P)
		copy(fb.flash, image)
		env, _ := newTestEnv(t, nil, fakeEnvOpts{board: fb})
		var got []byte
		err := runPlanTest(t, env, board, flashPlan{save: func(d []byte) error { got = d; return nil }})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != size || !bytes.Equal(got[:700], image) || !bytes.Equal(trimImage(got)[:700], image) || len(trimImage(got)) != 704 {
			t.Fatalf("%s: bad read: %d bytes", board, len(got))
		}
		if fb.writes != 0 || fb.erases != 0 {
			t.Fatalf("%s: wrote to the board", board)
		}
	}
}

func TestBackupFailureStopsBeforeWrite(t *testing.T) {
	old := testImage(500)
	for _, c := range []struct {
		proto, board string
		sig          [3]byte
	}{{"avr109", "micro", sigATmega32u4}, {"stk500", "uno", sigATmega328P}} {
		fb := newFakeBoard(c.proto, c.sig)
		copy(fb.flash, old)
		env, _ := newTestEnv(t, nil, fakeEnvOpts{board: fb})
		err := runPlanTest(t, env, c.board, flashPlan{image: testImage(300), save: func([]byte) error { return errors.New("disk full") }})
		if !errors.Is(err, errBackupFailed) {
			t.Fatalf("%s: expected backup error, got %v", c.board, err)
		}
		if fb.erases != 0 || fb.writes != 0 || !bytes.Equal(fb.flash[:500], old) {
			t.Fatalf("%s: board was changed after a failed backup", c.board)
		}
		if !fb.left {
			t.Fatalf("%s: bootloader not left", c.board)
		}
		prog := newFlashProgress()
		prog.finish(err)
		if st := prog.snapshot(); !st.BackupFailed || st.State != flashError {
			t.Fatalf("%s: bad status %+v", c.board, st)
		}
	}
}

func TestFlashSavesBackupFirst(t *testing.T) {
	old := testImage(900)
	fb := newFakeBoard("stk500", sigATmega328P)
	copy(fb.flash, old)
	env, _ := newTestEnv(t, nil, fakeEnvOpts{board: fb})
	dir := t.TempDir()
	env.backupDir = func() string { return dir }
	env.now = func() time.Time { return time.Date(2026, 12, 10, 8, 5, 3, 0, time.Local) }
	board, _ := findFlashBoard("uno")
	prog := newFlashProgress()
	prog.begin(flashRequest{Port: "COM3", Board: "uno"})
	newImage := testImage(300)
	if err := runPlanTest(t, env, "uno", flashPlan{image: newImage, save: env.backupSaver(board, "COM3", prog)}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fb.flash[:300], newImage) {
		t.Fatal("new program not written")
	}
	list := listFwBackups(dir)
	if len(list) != 1 || list[0].File != "uno-2026-12-10_08-05-03.hex" || list[0].Board != "uno" || list[0].Bytes != 912 {
		t.Fatalf("bad list %+v", list)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, list[0].File))
	img, err := parseIntelHex(raw)
	if err != nil || !bytes.Equal(img[:900], old) {
		t.Fatalf("backup file differs from the old program: %v", err)
	}
	if prog.snapshot().Backup != list[0].File {
		t.Fatalf("status has no backup name: %+v", prog.snapshot())
	}
	if _, err := os.Stat(filepath.Join(dir, "uno-2026-12-10_08-05-03.json")); err != nil {
		t.Fatal("no .json file")
	}
}

func TestHexWriterRoundTrip(t *testing.T) {
	for _, n := range []int{1, 16, 17, 1000, 70000} {
		img := testImage(n)
		img[n-1] = 0x42
		out := writeIntelHex(img)
		if !bytes.HasSuffix(out, []byte(":00000001FF\r\n")) {
			t.Fatal("no end record")
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\r\n") {
			if len(line) > 1+2*(4+16+1) {
				t.Fatalf("record is too long: %s", line)
			}
		}
		got, err := parseIntelHex(out)
		if err != nil || !bytes.Equal(got, img) {
			t.Fatalf("n=%d round trip failed: %v", n, err)
		}
	}
}

func TestTrimImage(t *testing.T) {
	ff := func(n int) []byte { return bytes.Repeat([]byte{0xFF}, n) }
	cases := []struct {
		in   []byte
		want int
	}{
		{ff(100), 16},
		{append([]byte{1}, ff(99)...), 16},
		{append(bytes.Repeat([]byte{1}, 16), ff(50)...), 16},
		{append(bytes.Repeat([]byte{1}, 17), ff(50)...), 32},
		{bytes.Repeat([]byte{1}, 20), 32},
	}
	for i, c := range cases {
		if got := trimImage(c.in); len(got) != c.want {
			t.Errorf("case %d: %d bytes, want %d", i, len(got), c.want)
		}
	}
}

func TestBackupPruneAndNames(t *testing.T) {
	dir := t.TempDir()
	board, _ := findFlashBoard("micro")
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	for i := 0; i < 25; i++ {
		if _, err := saveFwBackup(dir, board, "COM3", testImage(40), start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// same second: new name
	n1, _ := saveFwBackup(dir, board, "COM3", testImage(40), start.Add(24*time.Minute))
	if n1 != "micro-2026-01-01_10-24-00-2.hex" {
		t.Fatalf("name %q", n1)
	}
	list := listFwBackups(dir)
	if len(list) != 20 {
		t.Fatalf("kept %d backups", len(list))
	}
	if list[0].File != n1 || list[1].File != "micro-2026-01-01_10-24-00.hex" {
		t.Fatalf("not newest first: %v %v", list[0].File, list[1].File)
	}
	jsons, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(jsons) != 20 {
		t.Fatalf("%d .json files left", len(jsons))
	}
	if _, err := os.Stat(filepath.Join(dir, "micro-2026-01-01_10-00-00.hex")); err == nil {
		t.Fatal("oldest backup was not removed")
	}
}

func TestRestoreRejectsBadNames(t *testing.T) {
	dir := t.TempDir()
	board, _ := findFlashBoard("micro")
	name, _ := saveFwBackup(dir, board, "COM3", testImage(40), time.Now())
	if _, err := loadFwBackup(dir, name, board, false); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.hex"), writeIntelHex(testImage(32)), 0o644)
	for _, bad := range []string{"", "../secret.hex", `..\secret.hex`, "sub/micro-2026-01-01_10-00-00.hex", name + "/", "C:micro.hex", "config.yaml", "micro-2026-01-01_10-00-00.json", filepath.Join(dir, name), "..", "."} {
		if _, err := loadFwBackup(dir, bad, board, true); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	// another chip needs force
	uno, _ := findFlashBoard("uno")
	if _, err := loadFwBackup(dir, name, uno, false); err == nil {
		t.Fatal("a backup of another chip family was accepted without force")
	}
	if _, err := loadFwBackup(dir, name, uno, true); err != nil {
		t.Fatalf("force failed: %v", err)
	}
	// the same family is fine (micro backup on a leonardo)
	leo, _ := findFlashBoard("leonardo")
	if _, err := loadFwBackup(dir, name, leo, false); err != nil {
		t.Fatalf("same family: %v", err)
	}
}

func TestCheckImageTooBig(t *testing.T) {
	uno, _ := findFlashBoard("uno")
	if _, err := checkImage(writeIntelHex(testImage(uno.FlashBytes+16)), uno); err == nil {
		t.Fatal("too big image accepted")
	}
	if _, err := checkImage(writeIntelHex(testImage(uno.FlashBytes)), uno); err != nil {
		t.Fatal(err)
	}
	if _, err := checkImage([]byte("junk"), uno); err == nil {
		t.Fatal("junk accepted")
	}
}

// the backup that was just written is never pruned, and "-10" sorts after "-9"
func TestBackupPruneKeepsNewAndSortsNumeric(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"micro-2026-01-01_10-00-00.hex", "micro-2026-01-01_10-00-00-9.hex", "micro-2026-01-01_10-00-00-10.hex"} {
		os.WriteFile(filepath.Join(dir, n), []byte(":00000001FF\n"), 0o644)
	}
	names := fwBackupFiles(dir)
	if names[0] != "micro-2026-01-01_10-00-00-10.hex" || names[1] != "micro-2026-01-01_10-00-00-9.hex" {
		t.Fatalf("order %v", names)
	}
	pruneFwBackups(dir, 1, "micro-2026-01-01_10-00-00.hex")
	if _, err := os.Stat(filepath.Join(dir, "micro-2026-01-01_10-00-00.hex")); err != nil {
		t.Fatal("protected backup was removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "micro-2026-01-01_10-00-00-9.hex")); err == nil {
		t.Fatal("old backup was kept")
	}
}

// the result shows while resume still runs (resume can scan all ports for ~30 s), and the job
// stays busy until resume returns
func TestFlashJobShowsResultBeforeResume(t *testing.T) {
	image := testImage(500)
	fb := newFakeBoard("avr109", sigATmega32u4)
	env, _ := newTestEnv(t, image, fakeEnvOpts{board: fb})
	j := &flashJob{prog: newFlashProgress()}
	release := make(chan struct{})
	inResume := make(chan struct{})
	req := flashRequest{Port: "COM3", Board: "micro", Sliders: 5, NoBackup: true}
	if err := j.start(env, req, func() {}, func() { close(inResume); <-release }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-inResume:
	case <-time.After(10 * time.Second):
		t.Fatal("resume not called")
	}
	if st := j.status(); st.State != flashDone {
		t.Fatalf("status during resume = %+v, want done", st)
	}
	if err := j.start(env, req, func() {}, func() {}); err == nil {
		t.Fatal("a second job started while resume runs")
	}
	close(release)
	for i := 0; i < 200; i++ {
		j.mu.Lock()
		busy := j.busy
		j.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job still busy after resume")
}

// onFlashed runs after a good program flash only, with the request, and is set under the lock
func TestFlashJobOnFlashedRunsAfterGoodFlash(t *testing.T) {
	image := testImage(500)
	fb := newFakeBoard("avr109", sigATmega32u4)
	env, _ := newTestEnv(t, image, fakeEnvOpts{board: fb})
	j := &flashJob{prog: newFlashProgress()}
	got := make(chan string, 1)
	j.setOnFlashed(func(req flashRequest) { got <- req.Lights })
	done := make(chan struct{})
	req := flashRequest{Port: "COM3", Board: "micro", Sliders: 5, NoBackup: true, Lights: "normal"}
	if err := j.start(env, req, func() {}, func() { close(done) }); err != nil {
		t.Fatal(err)
	}
	select {
	case lights := <-got:
		if lights != "normal" {
			t.Fatalf("lights = %q, want normal", lights)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("onFlashed did not run")
	}
	<-done
}
