package deej

import (
	"bytes"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"
	"time"
)

// bytes around the pin table of a real board program (a 5 slider Micro built with A0 A1 A2 A3 A7)
const ownerPinTableHex = "0000000102d9022202170268022602440200c18081000000120013001400150019007c000d0a00ff"

func embeddedImage(t *testing.T, board string, n int) []byte {
	t.Helper()
	data, err := loadFirmwareFrom(firmwareFS, board, n)
	if err != nil {
		t.Fatal(err)
	}
	img, err := parseIntelHex(data)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestFindPinsInEmbeddedFirmware(t *testing.T) {
	for _, b := range flashBoards {
		for n := 2; n <= maxFlashSliders; n++ {
			if got := findFirmwarePins(embeddedImage(t, b.ID, n), b); !reflect.DeepEqual(got, defaultPins(6)) {
				t.Errorf("%s-%d: pins %v", b.ID, n, got)
			}
		}
	}
}

func TestFindPinsInOwnerProgram(t *testing.T) {
	data, _ := hex.DecodeString(ownerPinTableHex)
	micro, _ := findFlashBoard("micro")
	if got := findFirmwarePins(data, micro); !reflect.DeepEqual(got, []int{0, 1, 2, 3, 7}) {
		t.Fatalf("pins %v", got)
	}
	// two tables: deej does not know
	if got := findFirmwarePins(append(append([]byte{}, data...), data...), micro); got != nil {
		t.Fatalf("two tables gave %v", got)
	}
}

func TestPatchFirmwarePins(t *testing.T) {
	for _, b := range flashBoards {
		img := embeddedImage(t, b.ID, 5)
		pins := []int{0, 1, 2, 3, b.AnalogPins - 1}
		out, err := patchFirmwarePins(img, b, pins)
		if err != nil {
			t.Fatal(b.ID, err)
		}
		if got := findFirmwarePins(out, b); !reflect.DeepEqual(got[:5], pins) {
			t.Fatalf("%s: pins after patch %v", b.ID, got)
		}
		diff := 0
		for i := range img {
			if img[i] != out[i] {
				diff++
			}
		}
		if diff < 1 || diff > 2 || len(out) != len(img) {
			t.Fatalf("%s: %d bytes changed", b.ID, diff)
		}
		if same, _ := patchFirmwarePins(img, b, defaultPins(5)); !bytes.Equal(same, img) {
			t.Fatal("default pins changed the image")
		}
	}
	// the 1 slider firmware has no table
	micro, _ := findFlashBoard("micro")
	if _, err := patchFirmwarePins(embeddedImage(t, "micro", 1), micro, []int{1}); err == nil {
		t.Fatal("patched a firmware without a table")
	}
}

func TestCheckPins(t *testing.T) {
	micro, _ := findFlashBoard("micro")
	uno, _ := findFlashBoard("uno")
	if p, err := checkPins(micro, 3, nil); err != nil || !reflect.DeepEqual(p, []int{0, 1, 2}) {
		t.Fatal(p, err)
	}
	if _, err := checkPins(micro, 5, []int{0, 1, 2, 3, 11}); err != nil {
		t.Fatal(err)
	}
	bad := []struct {
		b       flashBoard
		sliders int
		pins    []int
	}{
		{micro, 5, []int{0, 1, 2, 3}}, // wrong count
		{micro, 3, []int{0, 1, 1}},    // twice
		{micro, 2, []int{0, 12}},      // no A12
		{uno, 2, []int{0, 6}},         // Uno has A0-A5
		{micro, 1, []int{3}},          // 1 slider firmware reads A0 only
		{micro, 2, []int{-1, 0}},      // negative
	}
	for _, c := range bad {
		if _, err := checkPins(c.b, c.sliders, c.pins); err == nil {
			t.Errorf("%s %d %v: no error", c.b.ID, c.sliders, c.pins)
		}
	}
}

// a board whose program reads other pins: the job stops before the erase, and says which pins
func TestFlashStopsWhenPinsDiffer(t *testing.T) {
	owner, _ := hex.DecodeString(ownerPinTableHex)
	image := embeddedImage(t, "micro", 5)
	run := func(req flashRequest) (*fakeBoard, flashStatus, error) {
		fb := newFakeBoard("avr109", sigATmega32u4)
		copy(fb.flash[0x1000:], owner)
		env, _ := newTestEnv(t, nil, fakeEnvOpts{board: fb})
		env.firmware = func(string, int) ([]byte, error) { return testHex(image), nil }
		env.backupDir = func() string { return t.TempDir() }
		env.now = func() time.Time { return time.Date(2026, 12, 10, 8, 5, 3, 0, time.Local) }
		j := &flashJob{prog: newFlashProgress()}
		done := make(chan struct{})
		if err := j.start(env, req, func() {}, func() { close(done) }); err != nil {
			t.Fatal(err)
		}
		<-done
		st := j.status()
		return fb, st, nil
	}
	req := flashRequest{Port: "COM3", Board: "micro", Sliders: 5}
	fb, st, _ := run(req)
	if st.State != flashError || !st.PinsDiffer || !reflect.DeepEqual(st.BoardPins, []int{0, 1, 2, 3, 7}) {
		t.Fatalf("status %+v", st)
	}
	if fb.erases != 0 || fb.writes != 0 || !fb.left {
		t.Fatalf("erases %d writes %d left %v", fb.erases, fb.writes, fb.left)
	}

	req.Pins = []int{0, 1, 2, 3, 7}
	fb, st, _ = run(req)
	if st.State != flashDone {
		t.Fatalf("same pins: %+v", st)
	}
	micro, _ := findFlashBoard("micro")
	if got := findFirmwarePins(fb.flash[:len(image)], micro); !reflect.DeepEqual(got[:5], req.Pins) {
		t.Fatalf("pins written %v", got)
	}

	req.Pins, req.AllowPinChange = nil, true
	if _, st, _ = run(req); st.State != flashDone {
		t.Fatalf("allow: %+v", st)
	}
	if !errors.Is(&pinsDifferError{}, errPinsDiffer) {
		t.Fatal("errors.Is")
	}
}
