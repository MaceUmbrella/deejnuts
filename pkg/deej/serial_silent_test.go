package deej

import (
	"io"
	"testing"
	"time"

	"github.com/jacobsa/go-serial/serial"
	"go.uber.org/zap"
)

func silentTestSerial(port string) *SerialIO {
	cfg := &CanonicalConfig{AutoReconnect: true}
	cfg.ConnectionInfo.COMPort = port
	cfg.ConnectionInfo.BaudRate = 9600
	return &SerialIO{
		deej:        &Deej{config: cfg, logger: zap.NewNop().Sugar(), notifier: &fakeNotifier{}},
		logger:      zap.NewNop().Sugar(),
		stopChannel: make(chan bool),
	}
}

// fakeResolve replaces the port list and the probe. probed records the ports deej listened to
func fakeResolve(t *testing.T, names []string, board string, probed *[]string) {
	oldList, oldFind := listPortsForResolve, findPortForResolve
	listPortsForResolve = func() ([]PortInfo, error) {
		out := make([]PortInfo, 0, len(names))
		for _, n := range names {
			out = append(out, PortInfo{Name: n})
		}
		return out, nil
	}
	findPortForResolve = func(ports []string, _ int) (*ProbeResult, []ProbeResult) {
		*probed = append(*probed, ports...)
		results := make([]ProbeResult, 0, len(ports))
		var found *ProbeResult
		for _, p := range ports {
			r := ProbeResult{Port: p}
			if p == board {
				r.NumSliders = 5
				found = &r
			}
			results = append(results, r)
		}
		return found, results
	}
	t.Cleanup(func() { listPortsForResolve, findPortForResolve = oldList, oldFind })
}

func TestMarkSilentIfQuiet(t *testing.T) {
	sio := silentTestSerial(autoCOMPort)
	now := time.Now()
	sio.connectedAt = now
	sio.lastGoodPort = "COM3"

	if sio.markSilentIfQuiet("COM3", now.Add(noDataTimeout-time.Second)) {
		t.Fatal("silent too early")
	}
	// a good line resets the clock
	sio.lastLineAt = now.Add(3 * time.Second)
	if sio.markSilentIfQuiet("COM3", now.Add(noDataTimeout+time.Second)) {
		t.Fatal("silent although a line came 3 s after the open")
	}
	if !sio.markSilentIfQuiet("COM3", now.Add(3*time.Second+noDataTimeout)) {
		t.Fatal("not silent after noDataTimeout without a line")
	}
	if sio.silentPort != "COM3" || sio.lastGoodPort != "" || !sio.lastAutoProbeAt.IsZero() {
		t.Fatalf("silent=%q lastGood=%q probeAt=%v", sio.silentPort, sio.lastGoodPort, sio.lastAutoProbeAt)
	}
}

// auto mode: the last good port is opened without a probe, except after it went silent (the
// name can belong to another device now): then deej probes and finds the board elsewhere
func TestResolveSkipsSilentLastGoodPort(t *testing.T) {
	var probed []string
	fakeResolve(t, []string{"COM3", "COM5"}, "COM5", &probed)

	sio := silentTestSerial(autoCOMPort)
	sio.lastGoodPort = "COM3"
	if port, err := sio.resolvePort(); err != nil || port != "COM3" || len(probed) != 0 {
		t.Fatalf("before silence: port=%q err=%v probed=%v, want COM3 without a probe", port, err, probed)
	}

	sio.connectedAt = time.Now().Add(-2 * noDataTimeout)
	if !sio.markSilentIfQuiet("COM3", time.Now()) {
		t.Fatal("COM3 must count as silent")
	}
	if port, err := sio.resolvePort(); err != nil || port != "COM5" {
		t.Fatalf("after silence: port=%q err=%v, want COM5", port, err)
	}
	if len(probed) == 0 {
		t.Fatal("deej must probe after the last good port went silent")
	}
}

// a chosen com_port that is present but silent is not opened blindly again: deej looks for the
// board on the other ports ("Board found on")
func TestResolveSkipsSilentFixedPort(t *testing.T) {
	var probed []string
	fakeResolve(t, []string{"COM3", "COM7"}, "COM7", &probed)

	sio := silentTestSerial("COM3")
	if port, _ := sio.resolvePort(); port != "COM3" {
		t.Fatalf("fixed port before silence = %q, want COM3", port)
	}
	sio.silentPort = "COM3"
	if port, err := sio.resolvePort(); err != nil || port != "COM7" {
		t.Fatalf("fixed port after silence: port=%q err=%v, want COM7", port, err)
	}
}

// a port that opens but never sends is closed after noDataTimeout and deej looks again
// (before, a read on it waited forever and deej stayed "connected")
func TestSilentPortIsDropped(t *testing.T) {
	if testing.Short() {
		t.Skip("waits noDataTimeout")
	}
	var probed []string
	fakeResolve(t, []string{"COM3"}, "", &probed)

	pr, pw := io.Pipe()
	defer pw.Close()
	old := serialOpen
	serialOpen = func(serial.OpenOptions) (io.ReadWriteCloser, error) { return pipeConn{pr, pw}, nil }
	defer func() { serialOpen = old }()

	sio := silentTestSerial("COM3")
	sio.deej.config.AutoReconnect = false // only the drop is tested here
	if err := sio.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(noDataTimeout + 3*time.Second)
	for sio.connected && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sio.connected {
		t.Fatal("still connected to a port that sends nothing")
	}
	if sio.silentPort != "COM3" {
		t.Fatalf("silentPort = %q, want COM3", sio.silentPort)
	}
}

type pipeConn struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func (p pipeConn) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p pipeConn) Write(b []byte) (int, error) { return len(b), nil }
func (p pipeConn) Close() error                { p.r.Close(); return nil }
