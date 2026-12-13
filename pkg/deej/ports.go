package deej

import (
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jacobsa/go-serial/serial"
	bugst "go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// autoCOMPort is the special com_port value that makes deej find the board by itself
const autoCOMPort = "auto"

// how long we listen on a port while probing it. most arduino boards reset when
// a serial connection is opened, and the bootloader can take ~1.5-2 seconds before
// the sketch starts sending slider values again
const portProbeDuration = 3500 * time.Millisecond

// how long a probe waits for its port to close before it returns
const portCloseWait = 500 * time.Millisecond

// PortInfo describes a serial port present on this machine
type PortInfo struct {
	Name    string `json:"name"`
	Product string `json:"product"`
	VID     string `json:"vid"`
	PID     string `json:"pid"`
	IsUSB   bool   `json:"isUsb"`
	Likely  bool   `json:"likely"` // looks like a common arduino/usb-serial chip
}

// ProbeResult is the outcome of listening on a single port for deej-formatted data
type ProbeResult struct {
	Port       string    `json:"port"`
	BaudRate   int       `json:"baudRate"`
	IsDeej     bool      `json:"isDeej"`
	NumSliders int       `json:"numSliders"`
	Values     []float32 `json:"values"`
	Error      string    `json:"error,omitempty"`
}

// usb vendor ids of boards and usb-serial chips commonly used for deej builds
var knownArduinoVIDs = map[string]bool{
	"2341": true, // arduino
	"2A03": true, // arduino.org
	"1A86": true, // wch ch340/ch341
	"0403": true, // ftdi
	"10C4": true, // silicon labs cp210x
	"1B4F": true, // sparkfun
	"239A": true, // adafruit
	"303A": true, // espressif
	"2E8A": true, // raspberry pi (pico)
}

// ListSerialPorts returns all serial ports currently present, best candidates first
func ListSerialPorts() ([]PortInfo, error) {
	details, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}

	ports := make([]PortInfo, 0, len(details))
	for _, d := range details {
		info := PortInfo{
			Name:    d.Name,
			Product: strings.TrimSpace(d.Product),
			VID:     strings.ToUpper(d.VID),
			PID:     strings.ToUpper(d.PID),
			IsUSB:   d.IsUSB,
		}

		product := strings.ToLower(info.Product)
		info.Likely = knownArduinoVIDs[info.VID] ||
			strings.Contains(product, "arduino") ||
			strings.Contains(product, "ch340") ||
			strings.Contains(product, "usb-serial") ||
			strings.Contains(product, "usb serial")

		ports = append(ports, info)
	}

	sort.SliceStable(ports, func(i, j int) bool {
		if ports[i].Likely != ports[j].Likely {
			return ports[i].Likely
		}
		if ports[i].IsUSB != ports[j].IsUSB {
			return ports[i].IsUSB
		}
		return comPortLess(ports[i].Name, ports[j].Name)
	})

	return ports, nil
}

// sorts COM3 before COM10
func comPortLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// ProbePort opens a port and listens for deej-formatted lines for up to the given duration
func ProbePort(port string, baudRate int, duration time.Duration) ProbeResult {
	return probePort(port, baudRate, duration, nil)
}

// probePort is ProbePort that also ends early when stop closes
func probePort(port string, baudRate int, duration time.Duration, stop <-chan struct{}) ProbeResult {
	result := ProbeResult{Port: port, BaudRate: baudRate}

	conn, err := serial.Open(serial.OpenOptions{
		PortName:              port,
		BaudRate:              uint(baudRate),
		DataBits:              8,
		StopBits:              1,
		MinimumReadSize:       0,
		InterCharacterTimeout: 200, // makes reads return periodically even when the port is silent
	})
	if err != nil {
		result.Error = describePortError(err)
		return result
	}
	// close before returning, so the caller can open the port again at once. on some drivers
	// close waits for a read that never returns: then give up waiting after a short time and
	// let the close finish in the background (Start retries a busy port for a moment)
	defer func() {
		closed := make(chan struct{})
		go func() {
			conn.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(portCloseWait):
		}
	}()

	type chunk struct {
		data []byte
		err  error
	}

	// read on a separate goroutine: some drivers ignore the read timeout, and a probe
	// must never hang the caller. closing the port at the end unblocks the reader
	chunks := make(chan chunk, 16)
	done := make(chan struct{})
	defer close(done)

	go func() {
		buf := make([]byte, 256)
		for {
			n, err := conn.Read(buf)
			if err == io.EOF {
				// linux reports a read timeout on a silent port as EOF
				err = nil
			}

			c := chunk{data: append([]byte(nil), buf[:n]...), err: err}
			select {
			case chunks <- c:
			case <-done:
				return
			}

			if err != nil {
				return
			}
			if n == 0 {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}()

	timeout := time.After(duration)
	pending := ""
	matches := 0

	for {
		var c chunk
		select {
		case <-timeout:
			result.IsDeej = matches > 0
			return result
		case <-stop:
			result.IsDeej = matches >= 3
			return result
		case c = <-chunks:
		}

		if c.err != nil {
			result.Error = describePortError(c.err)
			return result
		}

		pending += string(c.data)

		for {
			idx := strings.IndexByte(pending, '\n')
			if idx < 0 {
				break
			}

			line := pending[:idx+1]
			pending = pending[idx+1:]

			if values, ok := parseSliderLine(line); ok {
				matches++
				result.NumSliders = len(values)
				result.Values = values

				// a couple of good lines in a row is plenty of evidence
				if matches >= 3 {
					result.IsDeej = true
					return result
				}
			}
		}

		// avoid unbounded growth when a device sends garbage without newlines
		if len(pending) > 4096 {
			pending = ""
		}
	}
}

// DetectDeejPorts probes every port in parallel and returns the results, deej boards first
func DetectDeejPorts(baudRates []int) ([]ProbeResult, error) {
	ports, err := ListSerialPorts()
	if err != nil {
		return nil, err
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results []ProbeResult
	)

	for _, p := range ports {
		wg.Add(1)
		go func(port string) {
			defer wg.Done()

			var last ProbeResult
			for _, baud := range baudRates {
				last = ProbePort(port, baud, portProbeDuration)

				// a busy or missing port won't get better with a different baud rate
				if last.IsDeej || last.Error != "" {
					break
				}
			}

			mu.Lock()
			results = append(results, last)
			mu.Unlock()
		}(p.Name)
	}

	wg.Wait()

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].IsDeej != results[j].IsDeej {
			return results[i].IsDeej
		}
		return comPortLess(results[i].Port, results[j].Port)
	})

	return results, nil
}

// findDeejPort probes the given ports in parallel and returns as soon as one of them sends
// deej lines, instead of waiting for every other port to time out. the other probes stop
// early. when no board answers, it returns all results (to tell a busy port from no board)
func findDeejPort(ports []string, baudRate int) (*ProbeResult, []ProbeResult) {
	if len(ports) == 0 {
		return nil, nil
	}

	stop := make(chan struct{})
	resultChan := make(chan ProbeResult, len(ports))

	for _, port := range ports {
		go func(port string) {
			resultChan <- probePort(port, baudRate, portProbeDuration, stop)
		}(port)
	}

	results := make([]ProbeResult, 0, len(ports))
	for range ports {
		result := <-resultChan
		if result.IsDeej {
			close(stop)
			return &result, nil
		}
		results = append(results, result)
	}
	close(stop)

	return nil, results
}

// parseSliderLine validates and converts a raw serial line into 0..1 slider values
func parseSliderLine(line string) ([]float32, bool) {
	if !strings.HasSuffix(line, "\r\n") {
		line = strings.TrimSuffix(line, "\n") + "\r\n"
	}
	var buf [16]int
	ints, ok := parseLineInts(line, buf[:0])
	if !ok {
		return nil, false
	}

	values := make([]float32, len(ints))
	for i, n := range ints {
		if n > 1023 {
			return nil, false
		}
		values[i] = float32(n) / 1023.0
	}

	return values, true
}

// parseLineInts accepts exactly the lines that match expectedLinePattern (CRLF required) and
// returns their numbers, reusing dst's memory. it does not check the 0..1023 range
func parseLineInts(line string, dst []int) ([]int, bool) {
	n := len(line)
	if n < 3 || line[n-2] != '\r' || line[n-1] != '\n' {
		return nil, false
	}

	dst = dst[:0]
	digits, value := 0, 0
	for i := 0; i < n-2; i++ {
		c := line[i]
		switch {
		case c >= '0' && c <= '9':
			digits++
			if digits > 4 {
				return nil, false
			}
			value = value*10 + int(c-'0')
		case c == '|' && digits > 0:
			dst = append(dst, value)
			digits, value = 0, 0
		default:
			return nil, false
		}
	}
	if digits == 0 {
		return nil, false
	}

	return append(dst, value), true
}

// how long Start keeps trying to open a busy port, and how often
const (
	portBusyRetryFor   = 1500 * time.Millisecond
	portBusyRetryEvery = 25 * time.Millisecond
)

// portListSignature names the ports that are present now, to notice when one is added or removed
// it only needs the port names, so it uses the plain name list (about 7 us on Windows) and not
// the detailed USB listing (about 2 ms): the reconnect loop calls it 4 times a second
func portListSignature() string {
	names, err := bugst.GetPortsList()
	if err != nil {
		return ""
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

// isPortBusy is true for "access is denied" and similar errors
func isPortBusy(err error) bool {
	return err != nil && describePortError(err) == portInUseMessage
}

// portInUseMessage is the probe error shown when another program holds the port
const portInUseMessage = "port is in use by another program"

func describePortError(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)

	switch {
	case strings.Contains(lower, "access is denied") || strings.Contains(lower, "permission") || strings.Contains(lower, "busy"):
		return portInUseMessage
	case strings.Contains(lower, "cannot find") || strings.Contains(lower, "no such file"):
		return "port not found"
	}

	return msg
}

// deviceChangeSignal wakes the reconnect loop when Windows reports a device change
var deviceChangeSignal = make(chan struct{}, 1)

// other listeners (the board watcher) get their own copy of each device change
var (
	deviceChangeSubsLock sync.Mutex
	deviceChangeSubs     []chan struct{}
)

// subscribeDeviceChange returns a channel that gets a signal for every device change. the
// reconnect loop keeps its own signal (deviceChangeSignal)
func subscribeDeviceChange() <-chan struct{} {
	ch := make(chan struct{}, 1)
	deviceChangeSubsLock.Lock()
	deviceChangeSubs = append(deviceChangeSubs, ch)
	deviceChangeSubsLock.Unlock()
	return ch
}

// unsubscribeDeviceChange removes a channel that subscribeDeviceChange gave out
func unsubscribeDeviceChange(ch <-chan struct{}) {
	deviceChangeSubsLock.Lock()
	defer deviceChangeSubsLock.Unlock()
	for i, c := range deviceChangeSubs {
		if (<-chan struct{})(c) == ch {
			deviceChangeSubs = append(deviceChangeSubs[:i], deviceChangeSubs[i+1:]...)
			return
		}
	}
}

// notifyDeviceChange is called from the window thread: it never blocks
func notifyDeviceChange() {
	select {
	case deviceChangeSignal <- struct{}{}:
	default:
	}

	deviceChangeSubsLock.Lock()
	for _, ch := range deviceChangeSubs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	deviceChangeSubsLock.Unlock()
}

const (
	reconnectFastEvery  = 250 * time.Millisecond
	reconnectFastWindow = 10 * time.Second
)

// reconnectPollInterval is how long the reconnect loop waits before it checks the ports again.
// sinceTrigger is the time since the disconnect or the last device change
func reconnectPollInterval(sinceTrigger time.Duration) time.Duration {
	if sinceTrigger < reconnectFastWindow {
		return reconnectFastEvery
	}
	return reconnectSlowEvery
}
