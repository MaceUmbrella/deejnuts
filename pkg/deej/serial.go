package deej

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/jacobsa/go-serial/serial"
	"go.uber.org/zap"

	"github.com/omriharel/deej/pkg/deej/util"
)

// errNoBoard is returned by Start when no_board is on: deej does not look for a board
var errNoBoard = errors.New("serial: no board mode")

// serialOpen opens a port. tests replace it
var serialOpen = serial.Open

// port listing and probing for resolvePort (tests replace them)
var (
	listPortsForResolve = ListSerialPorts
	findPortForResolve  = findDeejPort
)

// SerialIO provides a deej-aware abstraction layer to managing serial I/O
type SerialIO struct {
	deej   *Deej
	logger *zap.SugaredLogger

	stopChannel chan bool

	// no board mode was on at the last Start or reload (guarded by stateLock)
	noBoardOn bool
	// tests replace Start in the no board reload code
	startHook func() error

	// lastProbeSummary is the last "Board not found" answer that was logged
	lastProbeSummary string
	connected        bool
	connOptions      serial.OpenOptions
	conn             io.ReadWriteCloser

	// the com_port value this connection was made for ("auto" or a port name)
	configuredPort string

	// guards the fields below, which are read by the settings window
	// startLock makes Start run one at a time (wake-up, reconnect retry and resume can overlap)
	startLock    sync.Mutex
	stateLock    sync.Mutex
	paused       bool
	reconnecting bool
	liveValues   []float32
	lastLineAt   time.Time

	// when com_port is auto, don't keep re-probing the same set of ports (opening a port resets
	// most arduinos, including ones that aren't deej), only when a port appears or once a minute
	lastAutoProbePorts string
	lastAutoProbeAt    time.Time

	// the port of the last working connection, tried first on reconnect
	lastGoodPort string

	// a port that opened but sent no deej data (not the board, or a board that hangs): it is not
	// opened again without a probe, also when it is the chosen com_port. cleared by a good line
	silentPort string
	// when the current connection opened (the no-data check counts from here)
	connectedAt time.Time

	// the port of the last "Board found on" toast, so the same one is not announced again
	lastToastedPort string

	// the current volume of a slider's targets (set by the session map), where a keyboard step
	// starts when no board is connected. ok is false when the slider has no session
	currentTargetVolume func(slider int) (float32, bool)

	// sliders moved with InjectValue, whose virtual value is a real position
	virtualTouched map[int]bool

	// after a (re)connect, the first readings jump every slider to its position at once.
	// until settleUntil, volume increases are ramped instead (smooth_volume_on_connect)
	justConnected bool
	settleUntil   time.Time

	health boardHealth

	// called (without stateLock) when the connection or the paused state changes
	onConnectionChange func()

	// slider positions set from the keyboard or the settings window, for use without a board
	virtualValues []float32

	// called (without stateLock) after a keyboard step or a popup drag, to save the position
	onVirtualMove func(slider int, position float32)

	// volume last set by a keyboard step, per slider (slider index → volume). a keyboard step
	// starts from it, not from the physical slider, until that slider moves. guarded by stateLock
	keyboardVolumes map[int]float32

	// reused by handleLine for the numbers of a line (only the serial read goroutine uses it)
	lineNumbers []int

	// last raw lines for the diagnostics report
	rawLines lineRing

	lastKnownNumSliders int

	// board lights: the commands sent last (see boardlights.go), guarded by lightsLock
	lightsLock sync.Mutex
	writeLock  sync.Mutex // also guards conn and connected when they are assigned
	writeBusy  bool       // a board write timed out and is still running, guarded by writeLock
	lightsSent string

	currentSliderPercentValues []float32

	sliderMoveConsumers []chan SliderMoveEvent
}

// SliderMoveEvent represents a single slider move captured by deej
type SliderMoveEvent struct {
	SliderID     int
	PercentValue float32

	// Position is the reading after dead zone and invert, before the curve (0..1). The mode slider uses it
	Position float32
}

var expectedLinePattern = regexp.MustCompile(`^\d{1,4}(\|\d{1,4})*\r\n$`)

// NewSerialIO creates a SerialIO instance that uses the provided deej
// instance's connection info to establish communications with the arduino chip
func NewSerialIO(deej *Deej, logger *zap.SugaredLogger) (*SerialIO, error) {
	logger = logger.Named("serial")

	sio := &SerialIO{
		deej:                deej,
		logger:              logger,
		stopChannel:         make(chan bool),
		connected:           false,
		conn:                nil,
		sliderMoveConsumers: []chan SliderMoveEvent{},
	}

	logger.Debug("Created serial i/o instance")

	// respond to config changes
	sio.setupOnConfigReload()

	return sio, nil
}

// Start attempts to connect to our arduino chip
func (sio *SerialIO) Start() error {
	sio.startLock.Lock()
	defer sio.startLock.Unlock()

	// no board mode: never look for a board, never open a port
	if sio.deej.config.NoBoard {
		sio.stateLock.Lock()
		sio.noBoardOn = true
		sio.stateLock.Unlock()
		return errNoBoard
	}

	// don't allow multiple concurrent connections
	if sio.connected {
		sio.logger.Warn("Already connected, can't start another without closing first")
		return errors.New("serial: connection already active")
	}

	// set minimum read size according to platform (0 for windows, 1 for linux)
	// this prevents a rare bug on windows where serial reads get congested,
	// resulting in significant lag
	minimumReadSize := 0
	if runtime.GOOS != "windows" {
		minimumReadSize = 1
	}

	portName, err := sio.resolvePort()
	if err != nil {
		return err
	}

	sio.connOptions = serial.OpenOptions{
		PortName:        portName,
		BaudRate:        uint(sio.deej.config.ConnectionInfo.BaudRate),
		DataBits:        8,
		StopBits:        1,
		MinimumReadSize: uint(minimumReadSize),
	}

	sio.logger.Debugw("Attempting serial connection",
		"comPort", sio.connOptions.PortName,
		"baudRate", sio.connOptions.BaudRate,
		"minReadSize", minimumReadSize)

	// a port can be busy for a moment: a probe that is still closing it, or a board that the
	// os has just added. try again for a short time instead of waiting for the next retry
	openStarted := time.Now()
	var conn io.ReadWriteCloser
	for {
		conn, err = serialOpen(sio.connOptions)
		if err == nil || !isPortBusy(err) || time.Since(openStarted) > portBusyRetryFor {
			break
		}
		time.Sleep(portBusyRetryEvery)
	}
	if err != nil {

		// might need a user notification here, TBD
		sio.logger.Warnw("Failed to open serial connection", "error", err)
		return fmt.Errorf("open serial connection: %w", err)
	}

	namedLogger := sio.logger.Named(strings.ToLower(sio.connOptions.PortName))
	if !setSerialWriteTimeout(conn) {
		namedLogger.Warn("Could not set a write timeout on the port")
	}

	namedLogger.Infow("Connected", "conn", conn)
	sio.writeLock.Lock()
	sio.conn = conn
	sio.connected = true
	sio.writeLock.Unlock()

	sio.stateLock.Lock()
	sio.justConnected = true
	sio.lastGoodPort = portName
	sio.connectedAt = time.Now()
	sio.health.recordConnect()
	sio.stateLock.Unlock()
	// the mode slider picks its mode from the first reading after a connect (not after a reload)
	if sio.deej.modes != nil {
		sio.deej.modes.armConnectApply()
	}
	sio.notifyConnectionChange()

	// treat the first reading after every (re)connect like the very first one: all sliders get
	// re-applied, through the smooth ramp if it's on
	sio.lastKnownNumSliders = 0
	sio.configuredPort = sio.deej.config.ConnectionInfo.COMPort

	// tell the board what to do with its lights (after a delay: Uno and Nano reset when opened)
	go sio.deej.sendBoardLightsAfter(boardLightsConnectDelay)

	// read lines or await a stop
	go func() {
		defer recoverCrash()
		connReader := bufio.NewReader(sio.conn)
		readDone := make(chan struct{})
		defer close(readDone)
		lineChannel := sio.readLine(namedLogger, connReader, readDone)

		// the board sends at least one line a second (older programs send all the time). a port
		// that stays silent is not the board, or the board hangs: on Windows a read on it waits
		// forever, so without this check deej stayed "connected" to it and never looked again
		silenceCheck := time.NewTicker(time.Second)
		defer silenceCheck.Stop()

		for {
			select {
			case <-sio.stopChannel:
				sio.close(namedLogger)
				return
			case <-silenceCheck.C:
				if !sio.markSilentIfQuiet(portName, time.Now()) {
					continue
				}
				namedLogger.Warnw("No data from the port, looking for the board again", "after", noDataTimeout)
				sio.close(namedLogger)
				sio.scheduleReconnect()
				return
			case line, ok := <-lineChannel:
				if !ok {
					// the board went away (unplugged, reset, port closed by the os)
					namedLogger.Warn("Serial connection lost")
					sio.stateLock.Lock()
					sio.health.recordDisconnect()
					sio.stateLock.Unlock()
					sio.close(namedLogger)
					sio.scheduleReconnect()
					return
				}
				sio.handleLine(namedLogger, line)
			}
		}
	}()

	return nil
}

// resolvePort returns the port to connect to, finding the board if com_port is "auto"
func (sio *SerialIO) resolvePort() (string, error) {
	configured := sio.deej.config.ConnectionInfo.COMPort
	isAuto := strings.EqualFold(configured, autoCOMPort)

	notFound := fmt.Errorf("no deej board found on any serial port: %w", os.ErrNotExist)

	ports, err := listPortsForResolve()
	if err != nil {
		if !isAuto {
			return configured, nil
		}
		return "", fmt.Errorf("list serial ports: %w", err)
	}

	names := make([]string, 0, len(ports))
	present := false
	for _, p := range ports {
		names = append(names, p.Name)
		if strings.EqualFold(p.Name, configured) {
			present = true
		}
	}
	signature := strings.Join(names, ",")

	// a chosen port that exists is used as is. when it is gone (the board was plugged into
	// another usb port and got a new name), look for the board on the other ports
	sio.stateLock.Lock()
	silent := sio.silentPort
	lastGood := sio.lastGoodPort
	sio.stateLock.Unlock()
	if !isAuto && present && !strings.EqualFold(configured, silent) {
		return configured, nil
	}

	// the port that worked last time opens without a probe: no need to listen to every port.
	// not when it went silent: the name can belong to another device now
	if lastGood != "" && !strings.EqualFold(lastGood, silent) {
		for _, name := range names {
			if strings.EqualFold(name, lastGood) {
				return lastGood, nil
			}
		}
	}

	sio.stateLock.Lock()
	unchanged := signature == sio.lastAutoProbePorts && time.Since(sio.lastAutoProbeAt) < time.Minute
	sio.stateLock.Unlock()

	if unchanged {
		return "", notFound
	}

	sio.logger.Debugw("Looking for the board", "configured", configured, "ports", names)

	probeStarted := time.Now()
	found, results := findPortForResolve(names, sio.deej.config.ConnectionInfo.BaudRate)
	if found != nil {
		sio.stateLock.Lock()
		sio.lastProbeSummary = ""
		sio.stateLock.Unlock()
		sio.logger.Infow("Found deej board", "port", found.Port, "sliders", found.NumSliders,
			"took", time.Since(probeStarted).Round(time.Millisecond))
		if !isAuto {
			sio.stateLock.Lock()
			announce := !strings.EqualFold(sio.lastToastedPort, found.Port)
			sio.lastToastedPort = found.Port
			sio.stateLock.Unlock()
			if announce {
				sio.deej.notifier.Notify("Board found on "+found.Port,
					fmt.Sprintf("%s is not there. deej nuts uses %s now.", configured, found.Port))
			}
		}
		return found.Port, nil
	}

	// a busy port is most likely the board, held by another deej or a serial monitor, or just
	// added by the os. don't remember this probe, so the next try probes again
	for _, result := range results {
		if isAuto && result.Error == portInUseMessage {
			return "", fmt.Errorf("%s is in use by another program: %w", result.Port, os.ErrPermission)
		}
	}

	// say why the board was not found (only when the answer changes: the reconnect loop asks often)
	parts := make([]string, 0, len(results))
	for _, r := range results {
		why := r.Error
		if why == "" {
			why = "no deej data"
		}
		parts = append(parts, r.Port+": "+why)
	}
	summary := strings.Join(parts, "; ")
	sio.stateLock.Lock()
	newSummary := summary != sio.lastProbeSummary
	sio.lastProbeSummary = summary
	sio.stateLock.Unlock()
	if newSummary {
		sio.logger.Infow("Board not found", "configured", configured, "ports", summary)
	}

	if rememberProbe(results) {
		sio.stateLock.Lock()
		sio.lastAutoProbePorts = signature
		sio.lastAutoProbeAt = time.Now()
		sio.stateLock.Unlock()
	}

	return "", notFound
}

// noDataTimeout is how long an open port may stay without a good deej line before deej closes it
// and looks for the board again. the board sends at least once a second; Uno and Nano need about
// 2 s after the open (they reset)
const noDataTimeout = 5 * time.Second

// markSilentIfQuiet reports if the connection on port has had no good line for noDataTimeout. if
// so, it marks the port silent, forgets it as the last good port and allows a new probe at once
func (sio *SerialIO) markSilentIfQuiet(port string, now time.Time) bool {
	sio.stateLock.Lock()
	defer sio.stateLock.Unlock()
	last := sio.lastLineAt
	if last.Before(sio.connectedAt) {
		last = sio.connectedAt
	}
	if now.Sub(last) < noDataTimeout {
		return false
	}
	sio.silentPort = port
	if strings.EqualFold(sio.lastGoodPort, port) {
		sio.lastGoodPort = ""
	}
	sio.lastAutoProbeAt = time.Time{}
	sio.health.recordDisconnect()
	return true
}

// rememberProbe says if a probe without a board may skip the next probes of the same ports (for
// a minute). only when deej could listen to every port: a port that did not open (a board that
// was just plugged in shows in the list a moment before it opens, or it is busy) gets probed
// again at the next try. before, the board on a new usb port was found only after a minute
func rememberProbe(results []ProbeResult) bool {
	for _, r := range results {
		if r.Error != "" {
			return false
		}
	}
	return true
}

// Pause disconnects and keeps deej from reconnecting until Resume is called,
// which frees the port for detection from the settings window
func (sio *SerialIO) Pause() {
	sio.stateLock.Lock()
	sio.paused = true
	sio.stateLock.Unlock()

	sio.Stop()

	// give the read loop a moment to release the port
	for i := 0; i < 20 && sio.connected; i++ {
		time.Sleep(25 * time.Millisecond)
	}
	sio.notifyConnectionChange()
}

// Resume undoes Pause and reconnects
func (sio *SerialIO) Resume() {
	sio.stateLock.Lock()
	sio.paused = false
	sio.stateLock.Unlock()

	if sio.connected {
		sio.notifyConnectionChange()
		return
	}

	if err := sio.Start(); err != nil {
		sio.logger.Warnw("Failed to reconnect after resume", "error", err)
		sio.scheduleReconnect()
		sio.notifyConnectionChange()
	}
}

// setConnectionChangeHandler sets the function that is called when the connection state changes
func (sio *SerialIO) setConnectionChangeHandler(handler func()) {
	sio.stateLock.Lock()
	sio.onConnectionChange = handler
	sio.stateLock.Unlock()
}

func (sio *SerialIO) notifyConnectionChange() {
	// the keyboard slider shortcuts are off while a board is connected
	sio.deej.boardConnectionChanged()
	sio.stateLock.Lock()
	handler := sio.onConnectionChange
	sio.stateLock.Unlock()
	if handler != nil {
		handler()
	}
}

// scheduleReconnect keeps retrying the connection in the background if auto_reconnect is on
func (sio *SerialIO) scheduleReconnect() {
	if !sio.deej.config.AutoReconnect || sio.deej.config.NoBoard {
		return
	}

	sio.stateLock.Lock()
	if sio.reconnecting {
		sio.stateLock.Unlock()
		return
	}
	sio.reconnecting = true
	sio.stateLock.Unlock()

	go func() {
		defer recoverCrash()
		defer func() {
			sio.stateLock.Lock()
			sio.reconnecting = false
			sio.stateLock.Unlock()
		}()

		// a device-change message wakes the loop at once. after a disconnect or a change, check
		// the ports often for a short time. after that, check only every few seconds
		const (
			retryEvery     = reconnectSlowEvery
			afterChangeFor = 2 * time.Second // a new port can need a moment before it opens
		)

		lastSignature := portListSignature()
		lastTry := time.Now()
		trigger := time.Now() // the disconnect, or the last device change
		var changedAt time.Time

		for {
			timer := time.NewTimer(reconnectPollInterval(time.Since(trigger)))
			select {
			case <-deviceChangeSignal:
				timer.Stop()
				trigger = time.Now()
				changedAt = trigger // try to open the port even when the list looks the same
			case <-timer.C:
			}

			sio.stateLock.Lock()
			paused := sio.paused
			sio.stateLock.Unlock()

			if paused || sio.connected || !sio.deej.config.AutoReconnect || sio.deej.config.NoBoard {
				return
			}

			if signature := portListSignature(); signature != lastSignature {
				lastSignature = signature
				changedAt = time.Now()
				trigger = changedAt
			}

			recentChange := !changedAt.IsZero() && time.Since(changedAt) < afterChangeFor
			if !recentChange && time.Since(lastTry) < retryEvery {
				continue
			}
			lastTry = time.Now()

			if err := sio.Start(); err == nil {
				sio.logger.Info("Reconnected to the board")
				sio.deej.notifier.Notify("Connected again", fmt.Sprintf("deej nuts is connected to %s again.", sio.connOptions.PortName))
				return
			}
		}
	}()
}

// SerialStatus is a snapshot of the connection, for the settings window
type SerialStatus struct {
	Connected      bool      `json:"connected"`
	Port           string    `json:"port"`
	ConfiguredPort string    `json:"configuredPort"`
	Paused         bool      `json:"paused"`
	Reconnecting   bool      `json:"reconnecting"`
	Values         []float32 `json:"values"`
	Receiving      bool      `json:"receiving"`
	Virtual        bool      `json:"virtual"` // values come from the keyboard or settings window
	NoBoard        bool      `json:"noBoard"` // no_board is on: deej does not look for a board
}

// Status returns the current connection state and the latest raw slider values
func (sio *SerialIO) Status() SerialStatus {
	sio.stateLock.Lock()
	defer sio.stateLock.Unlock()

	status := SerialStatus{
		Connected:      sio.connected,
		ConfiguredPort: sio.deej.config.ConnectionInfo.COMPort,
		Paused:         sio.paused,
		Reconnecting:   sio.reconnecting,
		Receiving:      time.Since(sio.lastLineAt) < 2*time.Second,
		NoBoard:        sio.deej.config.NoBoard,
	}

	if sio.connected {
		status.Port = sio.connOptions.PortName
	}

	if status.Receiving {
		status.Values = append([]float32(nil), sio.liveValues...)
	} else if len(sio.virtualValues) > 0 {
		status.Values = append([]float32(nil), sio.virtualValues...)
		status.Virtual = true
	}

	return status
}

// Stop signals us to shut down our serial connection, if one is active
func (sio *SerialIO) Stop() {
	if sio.connected {
		sio.logger.Debug("Shutting down serial connection")
		// the read loop can be closing at the same moment (lost port after wake-up): never wait forever
		select {
		case sio.stopChannel <- true:
		case <-time.After(2 * time.Second):
			sio.logger.Warn("Serial read loop did not take the stop signal")
		}
	} else {
		sio.logger.Debug("Not currently connected, nothing to stop")
	}
}

// ForceReconnect closes the connection and opens it again, also when auto_reconnect is off. deej
// uses it after the PC wakes up, when the port can be dead without an error. it does nothing while
// the port is on loan (Pause) and leaves a running background retry alone
func (sio *SerialIO) ForceReconnect() {
	sio.stateLock.Lock()
	paused := sio.paused
	sio.stateLock.Unlock()
	if paused {
		return
	}

	sio.Stop()
	for i := 0; i < 40 && sio.connected; i++ {
		time.Sleep(25 * time.Millisecond)
	}

	sio.stateLock.Lock()
	retrying := sio.reconnecting
	sio.stateLock.Unlock()
	if retrying {
		return
	}

	if err := sio.Start(); err != nil {
		sio.logger.Warnw("Failed to reconnect", "error", err)
		sio.scheduleReconnect()
	}
}

// SubscribeToSliderMoveEvents returns an unbuffered channel that receives
// a sliderMoveEvent struct every time a slider moves
func (sio *SerialIO) SubscribeToSliderMoveEvents() chan SliderMoveEvent {
	ch := make(chan SliderMoveEvent)
	sio.sliderMoveConsumers = append(sio.sliderMoveConsumers, ch)

	return ch
}

func (sio *SerialIO) setupOnConfigReload() {
	configReloadedChannel := sio.deej.config.SubscribeToChanges()

	const stopDelay = 50 * time.Millisecond

	go func() {
		defer recoverCrash()
		for range configReloadedChannel {

			// make any config reload unset our slider number to ensure process volumes are being re-set
			// (the next read line will emit SliderMoveEvent instances for all sliders)\
			// this needs to happen after a small delay, because the session map will also re-acquire sessions
			// whenever the config file is reloaded, and we don't want it to receive these move events while the map
			// is still cleared. this is kind of ugly, but shouldn't cause any issues
			go func() {
				defer recoverCrash()
				sio.deej.syncBoardLights()
			}()

			go func() {
				<-time.After(stopDelay)
				// the re-applied sliders get the same hearing protection as a reconnect
				sio.stateLock.Lock()
				sio.justConnected = true
				sio.stateLock.Unlock()
				sio.lastKnownNumSliders = 0
			}()

			// no board mode: close the port when it turns on, look for the board when it turns off
			if sio.applyNoBoard() {
				continue
			}

			// if connection params have changed, attempt to stop and start the connection
			if sio.deej.config.ConnectionInfo.COMPort != sio.configuredPort ||
				uint(sio.deej.config.ConnectionInfo.BaudRate) != sio.connOptions.BaudRate {

				sio.logger.Info("Detected change in connection parameters, attempting to renew connection")
				sio.Stop()

				// let the connection close
				<-time.After(stopDelay)

				if err := sio.Start(); err != nil {
					sio.logger.Warnw("Failed to renew connection after parameter change", "error", err)
					sio.scheduleReconnect()
				} else {
					sio.logger.Debug("Renewed connection successfully")
				}
			}
		}
	}()
}

// applyNoBoard follows the no_board setting after a config reload. it returns true when it
// handled the change or no board mode is on, so the caller skips the connection checks
func (sio *SerialIO) applyNoBoard() bool {
	noBoard := sio.deej.config.NoBoard

	sio.stateLock.Lock()
	was := sio.noBoardOn
	sio.noBoardOn = noBoard
	sio.stateLock.Unlock()

	switch {
	case noBoard && !was:
		sio.logger.Info("No board mode is on, closing the connection")
		sio.Stop()
		for i := 0; i < 40 && sio.connected; i++ {
			time.Sleep(25 * time.Millisecond)
		}
		sio.notifyConnectionChange()
		return true
	case !noBoard && was:
		sio.logger.Info("No board mode is off, looking for the board")
		start := sio.Start
		if sio.startHook != nil {
			start = sio.startHook
		}
		if err := start(); err != nil {
			sio.logger.Warnw("Failed to connect after no board mode", "error", err)
			sio.scheduleReconnect()
		}
		sio.notifyConnectionChange()
		return true
	}
	return noBoard
}

func (sio *SerialIO) close(logger *zap.SugaredLogger) {
	// close first (it ends a write that hangs), then take writeLock only to clear the fields.
	// cancel what still runs first: on Windows an unfinished write keeps the port open after Close
	cancelSerialIO(sio.conn)
	if err := sio.conn.Close(); err != nil {
		logger.Warnw("Failed to close serial connection", "error", err)
	} else {
		logger.Debug("Serial connection closed")
	}

	sio.writeLock.Lock()
	sio.conn = nil
	sio.connected = false
	sio.writeLock.Unlock()
	sio.notifyConnectionChange()
}

// serialBatchDelay is the longest extra delay a slider move gets, in exchange for fewer wake-ups
const serialBatchDelay = 40 * time.Millisecond

// readLine reads lines until the port fails or done is closed (the consumer left: without done the
// goroutine would wait forever to hand over its last line)
func (sio *SerialIO) readLine(logger *zap.SugaredLogger, reader *bufio.Reader, done <-chan struct{}) chan string {
	ch := make(chan string)

	go func() {
		defer recoverCrash()
		defer close(ch)

		for {
			line, err := reader.ReadString('\n')
			if err != nil {

				if sio.deej.Verbose() {
					logger.Warnw("Failed to read line from serial", "error", err, "line", line)
				}

				// just ignore the line, the read loop will stop after this
				return
			}

			if sio.deej.Verbose() {
				logger.Debugw("Read new line", "line", line)
			}

			// deliver the line to the channel
			select {
			case ch <- line:
			case <-done:
				return
			}

			// the board sends a line about every 11 ms. when nothing more is waiting, rest a moment so
			// the next read takes several lines at once: far fewer wake-ups, every line still handled
			if reader.Buffered() == 0 {
				time.Sleep(serialBatchDelay)
			}
		}
	}()

	return ch
}

func (sio *SerialIO) handleLine(logger *zap.SugaredLogger, line string) {

	// this function receives an unsanitized line which is guaranteed to end with LF,
	// but most lines will end with CRLF. it may also have garbage instead of
	// deej-formatted values, so we must check for that! just ignore bad ones
	sio.rawLines.add(strings.TrimRight(line, "\r\n"))
	numbers, ok := parseLineInts(line, sio.lineNumbers)
	if !ok {
		sio.stateLock.Lock()
		sio.health.recordLine(false, nil)
		sio.stateLock.Unlock()
		return
	}
	sio.lineNumbers = numbers

	// keep the latest raw values around for the settings window's live preview. a line with a
	// number above 1023 is not shown there (the slider loop below drops it when it is the first)
	inRange := true
	for _, n := range numbers {
		if n > 1023 {
			inRange = false
			break
		}
	}
	if inRange {
		// liveValues is only read under stateLock, and every reader copies it (Status,
		// CurrentValues, health), so the slice is reused while the slider count stays the same
		sio.stateLock.Lock()
		if len(sio.liveValues) != len(numbers) {
			sio.liveValues = make([]float32, len(numbers))
		}
		for i, n := range numbers {
			sio.liveValues[i] = float32(n) / 1023.0
		}
		sio.lastLineAt = time.Now()
		sio.silentPort = ""
		sio.health.recordLine(true, numbers)
		sio.stateLock.Unlock()
	}
	numSliders := len(numbers)

	// update our slider count, if needed - this will send slider move events for all
	if numSliders != sio.lastKnownNumSliders {
		logger.Infow("Detected sliders", "amount", numSliders)

		sio.stateLock.Lock()
		if sio.justConnected {
			sio.justConnected = false
			sio.settleUntil = time.Now().Add(2 * time.Second)
		}
		sio.stateLock.Unlock()
		sio.lastKnownNumSliders = numSliders
		sio.currentSliderPercentValues = make([]float32, numSliders)

		// reset everything to be an impossible value to force the slider move event later
		for idx := range sio.currentSliderPercentValues {
			sio.currentSliderPercentValues[idx] = -1.0
		}
	}

	// for each slider:
	var moveEvents []SliderMoveEvent
	for sliderIdx, number := range numbers {

		// turns out the first line could come out dirty sometimes (i.e. "4558|925|41|643|220")
		// so let's check the first number for correctness just in case
		if sliderIdx == 0 && number > 1023 {
			sio.logger.Debugw("Got malformed line from serial, ignoring", "line", strings.TrimSuffix(line, "\r\n"))
			return
		}

		// map the value from raw to a "dirty" float between 0 and 1 (e.g. 0.15451...)
		dirtyFloat := float32(number) / 1023.0

		// apply deadzone, invert and response curve (global or per slider), giving a volume
		// scalar between 0.0 and 1.0 with 2 points of precision
		normalizedScalar := sio.deej.config.sliderVolume(sliderIdx, dirtyFloat)

		// check if it changes the desired state (could just be a jumpy raw slider value)
		if util.SignificantlyDifferent(sio.currentSliderPercentValues[sliderIdx], normalizedScalar, sio.deej.config.NoiseReductionLevel) {

			// if it does, update the saved value and create a move event
			sio.currentSliderPercentValues[sliderIdx] = normalizedScalar

			// the hand on the slider wins over the keyboard from now on
			sio.forgetKeyboardVolume(sliderIdx)

			moveEvents = append(moveEvents, SliderMoveEvent{
				SliderID:     sliderIdx,
				PercentValue: normalizedScalar,
				Position:     sio.deej.config.sliderPosition(dirtyFloat),
			})

			if sio.deej.Verbose() {
				logger.Debugw("Slider moved", "event", moveEvents[len(moveEvents)-1])
			}
		}
	}

	// deliver move events if there are any, towards all potential consumers
	if len(moveEvents) > 0 {
		for _, consumer := range sio.sliderMoveConsumers {
			for _, moveEvent := range moveEvents {
				consumer <- moveEvent
			}
		}
	}
}

// ReapplyAll makes the next reading re-apply every slider, ramping increases like a reconnect
func (sio *SerialIO) ReapplyAll() {
	sio.stateLock.Lock()
	sio.justConnected = true
	sio.stateLock.Unlock()
	sio.lastKnownNumSliders = 0
}

// Settling reports whether the connection was just (re)established, when slider readings jump
func (sio *SerialIO) Settling() bool {
	sio.stateLock.Lock()
	defer sio.stateLock.Unlock()
	return time.Now().Before(sio.settleUntil)
}

// CurrentValues returns each slider's volume as deej applies it (normalized, inverted if set),
// or nil when no slider data is coming in
func (sio *SerialIO) CurrentValues() []float32 {
	sio.stateLock.Lock()
	defer sio.stateLock.Unlock()

	source := sio.liveValues
	if time.Since(sio.lastLineAt) > 2*time.Second {
		if len(sio.virtualValues) == 0 {
			return nil
		}
		source = sio.virtualValues
	}

	values := make([]float32, len(source))
	for i, v := range source {
		values[i] = sio.deej.config.sliderVolume(i, v)
	}
	return values
}

// InjectValue moves a slider without the board (keyboard shortcuts, settings window).
// position is 0..1, before invert/curve/deadzone, like a reading from the board
func (sio *SerialIO) InjectValue(slider int, position float32) {
	sio.stateLock.Lock()
	delete(sio.keyboardVolumes, slider)
	sio.stateLock.Unlock()
	sio.injectPosition(slider, position)
	if hook := sio.onVirtualMove; hook != nil {
		hook(slider, position)
	}
}

// beginSettle makes volume increases ramp for a moment, like after a reconnect
func (sio *SerialIO) beginSettle() {
	sio.stateLock.Lock()
	sio.settleUntil = time.Now().Add(2 * time.Second)
	sio.stateLock.Unlock()
}

// injectSmooth sets a slider like InjectValue, but it does not count as a keyboard or popup move
// (the position is not saved). call beginSettle first so that increases ramp
func (sio *SerialIO) injectSmooth(slider int, position float32) {
	sio.stateLock.Lock()
	delete(sio.keyboardVolumes, slider)
	sio.stateLock.Unlock()
	sio.injectPosition(slider, position)
}

// forgetKeyboardVolume is called with stateLock held (from the line handler)
func (sio *SerialIO) forgetKeyboardVolume(slider int) {
	delete(sio.keyboardVolumes, slider)
}

// StepVolume moves a slider's volume one keyboard step up or down. it starts from the last
// keyboard volume of that slider, or else from the volume the slider gives now. the step is in
// volume percent, so curve and dead zone don't change its size
func (sio *SerialIO) StepVolume(slider int, stepPercent int, up bool) {
	if slider < 0 || slider > 63 {
		return
	}

	// the mode selector steps through the modes, one zone for each key press
	if sio.deej != nil && sio.deej.modes != nil && sio.deej.modes.isModeSlider(slider) {
		sio.deej.modes.StepZone(up)
		return
	}

	sio.stateLock.Lock()
	current, ok := sio.keyboardVolumes[slider]
	if !ok {
		switch {
		case time.Since(sio.lastLineAt) <= 2*time.Second && slider < len(sio.liveValues):
			current = sio.deej.config.sliderVolume(slider, sio.liveValues[slider])
		case slider < len(sio.virtualValues) && sio.virtualTouched[slider]:
			current = sio.deej.config.sliderVolume(slider, sio.virtualValues[slider])
		default:
			// no board and nothing set yet: start from the volume the targets have now
			hook := sio.currentTargetVolume
			sio.stateLock.Unlock()
			current = 1.0
			if hook != nil {
				if v, found := hook(slider); found {
					current = v
				}
			}
			sio.stateLock.Lock()
			if again, has := sio.keyboardVolumes[slider]; has {
				current = again
			}
		}
	}
	next := steppedPosition(current, stepPercent, up)
	if sio.keyboardVolumes == nil {
		sio.keyboardVolumes = map[int]float32{}
	}
	sio.keyboardVolumes[slider] = next
	for len(sio.virtualValues) <= slider {
		sio.virtualValues = append(sio.virtualValues, 0)
	}
	sio.virtualValues[slider] = next
	sio.stateLock.Unlock()

	event := SliderMoveEvent{SliderID: slider, PercentValue: next, Position: next}
	for _, consumer := range sio.sliderMoveConsumers {
		consumer <- event
	}
	if hook := sio.onVirtualMove; hook != nil {
		hook(slider, next)
	}
}

// injectPosition sends a raw slider position like the board would
func (sio *SerialIO) injectPosition(slider int, position float32) {
	if slider < 0 || slider > 63 {
		return
	}

	sio.stateLock.Lock()
	for len(sio.virtualValues) <= slider {
		sio.virtualValues = append(sio.virtualValues, 0)
	}
	sio.virtualValues[slider] = position
	if sio.virtualTouched == nil {
		sio.virtualTouched = map[int]bool{}
	}
	sio.virtualTouched[slider] = true
	sio.stateLock.Unlock()

	event := SliderMoveEvent{SliderID: slider, PercentValue: sio.deej.config.sliderVolume(slider, position), Position: sio.deej.config.sliderPosition(position)}
	for _, consumer := range sio.sliderMoveConsumers {
		consumer <- event
	}
}
