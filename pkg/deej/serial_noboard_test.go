package deej

import (
	"errors"
	"io"
	"sync/atomic"
	"testing"

	"github.com/jacobsa/go-serial/serial"
	"go.uber.org/zap"
)

func noBoardSerial(noBoard bool) *SerialIO {
	cfg := &CanonicalConfig{NoBoard: noBoard, AutoReconnect: true}
	cfg.ConnectionInfo.COMPort = "COM99"
	return &SerialIO{
		deej:        &Deej{config: cfg},
		logger:      zap.NewNop().Sugar(),
		stopChannel: make(chan bool),
	}
}

func TestNoBoardStartRefuses(t *testing.T) {
	var opened int32
	old := serialOpen
	serialOpen = func(serial.OpenOptions) (io.ReadWriteCloser, error) {
		atomic.AddInt32(&opened, 1)
		return nil, errors.New("must not open")
	}
	defer func() { serialOpen = old }()

	sio := noBoardSerial(true)
	if err := sio.Start(); !errors.Is(err, errNoBoard) {
		t.Fatalf("Start = %v, want errNoBoard", err)
	}
	if atomic.LoadInt32(&opened) != 0 {
		t.Fatal("a port was opened")
	}
	sio.scheduleReconnect()
	if sio.reconnecting {
		t.Fatal("reconnect must not start in no board mode")
	}
}

func TestNoBoardReloadStopsAndStarts(t *testing.T) {
	sio := noBoardSerial(false)
	sio.connected = true
	var starts int32
	sio.startHook = func() error { atomic.AddInt32(&starts, 1); return nil }

	stopped := make(chan bool, 1)
	go func() {
		<-sio.stopChannel
		sio.connected = false
		stopped <- true
	}()

	sio.deej.config.NoBoard = true
	if !sio.applyNoBoard() {
		t.Fatal("reload with no board must be handled")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("Stop was not called")
	}
	if !sio.Status().NoBoard {
		t.Fatal("Status().NoBoard must be true")
	}
	if atomic.LoadInt32(&starts) != 0 {
		t.Fatal("must not start in no board mode")
	}

	sio.deej.config.NoBoard = false
	sio.applyNoBoard()
	if atomic.LoadInt32(&starts) != 1 {
		t.Fatalf("starts = %d, want 1", starts)
	}
	if sio.Status().NoBoard {
		t.Fatal("Status().NoBoard must be false again")
	}
}

func TestKeyboardSlidersOnNoBoard(t *testing.T) {
	cfg := &CanonicalConfig{NoBoard: true}
	cfg.Hotkeys.KeyboardSliders = true
	d := &Deej{config: cfg}
	if !d.keyboardSlidersOn() {
		t.Fatal("keyboard sliders must be on with no board")
	}
	cfg.NoBoard = false
	cfg.Hotkeys.KeyboardSliders = false
	if d.keyboardSlidersOn() {
		t.Fatal("setting off must stay off")
	}
}
