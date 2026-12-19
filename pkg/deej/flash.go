package deej

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	bugserial "go.bug.st/serial"
	"go.uber.org/zap"
)

// firmware images, named <board>-<sliders>.hex (see firmware/README.md)
//
//go:embed firmware
var firmwareFS embed.FS

// total time limit for one flash job
const flashTotalTimeout = 120 * time.Second

var (
	errNoFirmware = errors.New("No firmware for this board yet")
	errNoSync     = errors.New("deej could not talk to the board")
)

// flashSignatureError means the chip on the port is not the chip of the chosen board
type flashSignatureError struct{ got, want [3]byte }

func (e *flashSignatureError) Error() string {
	return fmt.Sprintf("The chip on this port is not the chip of this board (found %02X %02X %02X, need %02X %02X %02X). deej wrote nothing.",
		e.got[0], e.got[1], e.got[2], e.want[0], e.want[1], e.want[2])
}

type flashBoard struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Protocol   string  `json:"-"` // "avr109" or "stk500"
	Bauds      []int   `json:"-"` // stk500 speeds to try, in order
	Signature  [3]byte `json:"-"`
	FlashBytes int     `json:"-"`          // flash space free for the program
	AnalogBase byte    `json:"-"`          // Arduino pin number of A0
	AnalogPins int     `json:"analogPins"` // analog pins A0..A(n-1) a slider can use
}

var (
	sigATmega32u4 = [3]byte{0x1E, 0x95, 0x87}
	sigATmega328P = [3]byte{0x1E, 0x95, 0x0F}
)

var flashBoards = []flashBoard{
	{ID: "micro", Name: "Arduino Micro or Pro Micro", Protocol: "avr109", Signature: sigATmega32u4, FlashBytes: 28672, AnalogBase: 18, AnalogPins: 12},
	{ID: "leonardo", Name: "Arduino Leonardo", Protocol: "avr109", Signature: sigATmega32u4, FlashBytes: 28672, AnalogBase: 18, AnalogPins: 12},
	{ID: "uno", Name: "Arduino Uno", Protocol: "stk500", Bauds: []int{115200}, Signature: sigATmega328P, FlashBytes: 32256, AnalogBase: 14, AnalogPins: 6},
	{ID: "nano", Name: "Arduino Nano", Protocol: "stk500", Bauds: []int{115200, 57600}, Signature: sigATmega328P, FlashBytes: 30720, AnalogBase: 14, AnalogPins: 8},
}

const (
	minFlashSliders = 1
	maxFlashSliders = 6
)

func findFlashBoard(id string) (flashBoard, bool) {
	for _, b := range flashBoards {
		if b.ID == id {
			return b, true
		}
	}
	return flashBoard{}, false
}

// isBootloaderPort reports whether the USB ids are those of a Caterina bootloader (Leonardo or Micro)
func isBootloaderPort(vid, pid string) bool {
	vid, pid = strings.ToUpper(vid), strings.ToUpper(pid)
	return (vid == "2341" || vid == "2A03") && (pid == "0036" || pid == "0037")
}

// guessFlashBoard picks a board from the USB ids of a port. it returns "" when it does not know
func guessFlashBoard(vid, pid string) string {
	vid, pid = strings.ToUpper(vid), strings.ToUpper(pid)
	switch vid {
	case "2341", "2A03":
		switch pid {
		case "0036", "8036":
			return "leonardo"
		case "0037", "8037":
			return "micro"
		case "0043", "0001", "0243":
			return "uno"
		}
	case "1B4F":
		switch pid {
		case "9203", "9204", "9205", "9206":
			return "micro"
		}
	case "1A86":
		if pid == "7523" {
			return "nano"
		}
	case "0403":
		if pid == "6001" {
			return "nano"
		}
	}
	return ""
}

func firmwareName(board string, sliders int) string {
	return fmt.Sprintf("firmware/%s-%d.hex", board, sliders)
}

// loadFirmwareFrom reads one image from fsys. a missing file gives errNoFirmware
func loadFirmwareFrom(fsys fs.FS, board string, sliders int) ([]byte, error) {
	data, err := fs.ReadFile(fsys, firmwareName(board, sliders))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errNoFirmware
		}
		return nil, err
	}
	return data, nil
}

// firmwareSliders lists the slider counts that have an image for the board
func firmwareSliders(fsys fs.FS, board string) []int {
	out := []int{}
	for n := minFlashSliders; n <= maxFlashSliders; n++ {
		if _, err := fs.Stat(fsys, firmwareName(board, n)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// ---------- port abstraction ----------

// flashPort is the part of a serial port the flash code uses (go.bug.st/serial.Port fits it)
type flashPort interface {
	io.ReadWriteCloser
	SetReadTimeout(t time.Duration) error
	SetDTR(dtr bool) error
	SetRTS(rts bool) error
	ResetInputBuffer() error
}

// flashEnv holds everything outside the protocols, so tests can replace it
type flashEnv struct {
	open     func(name string, baud int) (flashPort, error)
	list     func() ([]string, error)
	firmware func(board string, sliders int) ([]byte, error)
	ioWait   time.Duration // how long to wait for an answer from the board
	// eraseWait is how long to wait for the answer to a chip erase. a Caterina erase of the
	// whole app area takes about 1.9 s on a real Micro, longer than ioWait
	eraseWait time.Duration
	scale     int // divides every fixed delay (tests use a big number)

	backupDir func() string    // folder for program backups
	now       func() time.Time // clock for backup names
}

func defaultFlashEnv() *flashEnv {
	return &flashEnv{
		open: func(name string, baud int) (flashPort, error) {
			return bugserial.Open(name, &bugserial.Mode{BaudRate: baud})
		},
		list: func() ([]string, error) {
			ports, err := ListSerialPorts()
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(ports))
			for _, p := range ports {
				names = append(names, p.Name)
			}
			return names, nil
		},
		firmware: func(board string, sliders int) ([]byte, error) {
			return loadFirmwareFrom(firmwareFS, board, sliders)
		},
		ioWait:    1500 * time.Millisecond,
		eraseWait: 15 * time.Second,
		scale:     1,

		backupDir: func() string { return filepath.Join(configDir(), backupFolderName) },
		now:       time.Now,
	}
}

// sleep waits for d (divided by scale), and stops early when ctx ends
func (e *flashEnv) sleep(ctx context.Context, d time.Duration) error {
	if e.scale > 1 {
		d /= time.Duration(e.scale)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// flashIO wraps a port with reads that stop on timeout or when ctx ends
type flashIO struct {
	ctx     context.Context
	port    flashPort
	timeout time.Duration
}

var errFlashTimeout = errors.New("The board did not answer")

func newFlashIO(ctx context.Context, p flashPort, timeout time.Duration) *flashIO {
	return &flashIO{ctx: ctx, port: p, timeout: timeout}
}

func (f *flashIO) write(b []byte) error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	_, err := f.port.Write(b)
	return err
}

func (f *flashIO) read(n int) ([]byte, error) {
	return f.readWait(n, f.timeout)
}

// readWait reads n bytes and waits at most wait for them
func (f *flashIO) readWait(n int, wait time.Duration) ([]byte, error) {
	buf := make([]byte, 0, n)
	tmp := make([]byte, n)
	deadline := time.Now().Add(wait)
	for len(buf) < n {
		if err := f.ctx.Err(); err != nil {
			return buf, err
		}
		k, err := f.port.Read(tmp[:n-len(buf)])
		buf = append(buf, tmp[:k]...)
		if err != nil && err != io.EOF {
			return buf, err
		}
		if k == 0 {
			if time.Now().After(deadline) {
				return buf, errFlashTimeout
			}
			time.Sleep(time.Millisecond)
		}
	}
	return buf, nil
}

// exchange sends b and reads an answer of n bytes
func (f *flashIO) exchange(b []byte, n int) ([]byte, error) {
	if err := f.write(b); err != nil {
		return nil, err
	}
	return f.read(n)
}

// exchangeWait sends b and waits at most wait for an answer of n bytes
func (f *flashIO) exchangeWait(b []byte, n int, wait time.Duration) ([]byte, error) {
	if err := f.write(b); err != nil {
		return nil, err
	}
	return f.readWait(n, wait)
}

// ---------- progress ----------

const (
	flashIdle      = "idle"
	flashRunning   = "running"
	flashDone      = "done"
	flashError     = "error"
	flashCancelled = "cancelled"
)

// flashStatus is what the settings window reads
type flashStatus struct {
	State   string `json:"state"`
	Phase   string `json:"phase"`
	Percent int    `json:"percent"`
	Error   string `json:"error,omitempty"`
	Port    string `json:"port,omitempty"`
	Board   string `json:"board,omitempty"`
	Sliders int    `json:"sliders,omitempty"`
	Kind    string `json:"kind,omitempty"`   // flash, backup, restore or custom
	Backup  string `json:"backup,omitempty"` // file name of the copy saved by this job
	// BackupFailed is true when the job stopped because it could not save a copy of the program
	BackupFailed bool `json:"backupFailed,omitempty"`
	// BoardPins are the slider pins (0 = A0) of the program deej read from the board, when it found them
	BoardPins []int `json:"boardPins,omitempty"`
	// PinsDiffer is true when the job stopped because BoardPins differ from the chosen pins
	PinsDiffer bool `json:"pinsDiffer,omitempty"`
}

type flashProgress struct {
	mu sync.Mutex
	st flashStatus
}

func newFlashProgress() *flashProgress {
	return &flashProgress{st: flashStatus{State: flashIdle}}
}

func (p *flashProgress) set(phase string, percent int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st.Phase = phase
	p.st.Percent = percent
}

func (p *flashProgress) snapshot() flashStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.st
}

func (p *flashProgress) begin(req flashRequest) { p.beginKind(req, "flash") }

func (p *flashProgress) beginKind(req flashRequest, kind string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st = flashStatus{State: flashRunning, Phase: "Starting", Port: req.Port, Board: req.Board, Sliders: req.Sliders, Kind: kind}
}

func (p *flashProgress) setBackup(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st.Backup = name
}

func (p *flashProgress) setBoardPins(pins []int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st.BoardPins = pins
}

func (p *flashProgress) finish(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case err == nil:
		p.st.State, p.st.Phase, p.st.Percent, p.st.Error = flashDone, "Done", 100, ""
	case errors.Is(err, context.Canceled):
		p.st.State, p.st.Phase, p.st.Error = flashCancelled, "Stopped", ""
	case errors.Is(err, context.DeadlineExceeded):
		p.st.State, p.st.Phase, p.st.Error = flashError, "Stopped", "The job took too long. Disconnect the board, connect it again and try again."
	default:
		p.st.State, p.st.Phase, p.st.Error = flashError, "Stopped", err.Error()
		p.st.BackupFailed = errors.Is(err, errBackupFailed)
		p.st.PinsDiffer = errors.Is(err, errPinsDiffer)
	}
}

// ---------- job ----------

type flashRequest struct {
	Port     string `json:"port"`
	Board    string `json:"board"`
	Sliders  int    `json:"sliders"`
	NoBackup bool   `json:"noBackup"` // continue without a copy of the program on the board
	// Pins are the analog pins of the sliders (0 = A0), one per slider. empty = A0 to A(n-1)
	Pins []int `json:"pins,omitempty"`
	// AllowPinChange writes the chosen pins even when the program on the board uses other pins
	AllowPinChange bool `json:"allowPinChange,omitempty"`
	// Lights is the start mode of the board lights: normal, off, modes or activity (empty = normal)
	Lights string `json:"lights,omitempty"`
}

// flashPlan says what a job does after it talks to the bootloader and checks the chip.
// save gets the program that is on the board (the whole app area) before anything is erased.
// a nil save means no backup. a nil image means backup only
type flashPlan struct {
	image []byte
	save  func(data []byte) error
	// check runs after save, before anything is erased. an error stops the job (deej wrote nothing)
	check func(data []byte) error
}

// errBackupFailed marks a job that stopped because the copy of the program could not be made
var errBackupFailed = errors.New("deej could not save a copy of the program on your board")

func backupFailure(cause error) error {
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return cause
	}
	return fmt.Errorf("%w. deej wrote nothing. Select \"Flash without a backup\" to continue without a copy (%v)", errBackupFailed, cause)
}

// flashSpec is one board job, ready to run
type flashSpec struct {
	req   flashRequest
	kind  string
	board flashBoard
	plan  flashPlan
}

// checkBoardPort checks the board and the port of a request
func checkBoardPort(board, port string) (flashBoard, error) {
	b, ok := findFlashBoard(board)
	if !ok {
		return b, fmt.Errorf("Unknown board")
	}
	if strings.TrimSpace(port) == "" {
		return b, fmt.Errorf("Choose a port")
	}
	return b, nil
}

// prepare checks the request and loads the image. it opens no port
func (e *flashEnv) prepare(req flashRequest) (flashBoard, []byte, error) {
	board, ok := findFlashBoard(req.Board)
	if !ok {
		return board, nil, fmt.Errorf("Unknown board")
	}
	if req.Sliders < minFlashSliders || req.Sliders > maxFlashSliders {
		return board, nil, fmt.Errorf("Choose 1 to 6 sliders")
	}
	if strings.TrimSpace(req.Port) == "" {
		return board, nil, fmt.Errorf("Choose a port")
	}
	data, err := e.firmware(req.Board, req.Sliders)
	if err != nil {
		return board, nil, err
	}
	image, err := parseIntelHex(data)
	if err != nil {
		return board, nil, fmt.Errorf("The firmware file is not valid: %w", err)
	}
	if len(image) > board.FlashBytes {
		return board, nil, fmt.Errorf("The firmware is too big for this board")
	}
	pins, err := checkPins(board, req.Sliders, req.Pins)
	if err != nil {
		return board, nil, err
	}
	image, err = patchFirmwarePins(image, board, pins)
	if err != nil {
		return board, nil, err
	}
	// the firmware starts with lights mode 0 (normal), so that mode needs no patch
	if mode := lightModeDigit(req.Lights); mode != 0 {
		image, err = patchFirmwareLights(image, mode)
		if err != nil {
			return board, nil, err
		}
	}
	return board, image, nil
}

// flash writes the image to the board, without a backup. ctx ends the job
func (e *flashEnv) flash(ctx context.Context, board flashBoard, port string, image []byte, prog *flashProgress) error {
	return e.run(ctx, board, port, flashPlan{image: image}, prog)
}

// run does one job: backup, flash, or both (backup first). ctx ends the job
func (e *flashEnv) run(ctx context.Context, board flashBoard, port string, plan flashPlan, prog *flashProgress) error {
	switch board.Protocol {
	case "avr109":
		return e.flashAVR109(ctx, board, port, plan, prog)
	case "stk500":
		return e.flashSTK500(ctx, board, port, plan, prog)
	}
	return fmt.Errorf("Unknown board")
}

// flashJob runs one flash job at a time
type flashJob struct {
	mu     sync.Mutex
	prog   *flashProgress
	cancel context.CancelFunc
	busy   bool
	logger *zap.SugaredLogger // optional: one line per finished job
	// onFlashed runs after a program flash (kind "flash") finished without an error
	onFlashed func(req flashRequest)
}

var theFlashJob = &flashJob{prog: newFlashProgress()}

// setOnFlashed sets the function that runs after a good program flash. a request can come while an old job
// still runs, so the field is only changed under the lock
func (j *flashJob) setOnFlashed(fn func(req flashRequest)) {
	j.mu.Lock()
	j.onFlashed = fn
	j.mu.Unlock()
}

func (j *flashJob) status() flashStatus { return j.prog.snapshot() }

// start checks the request, then runs the job in the background. pause and resume free and take
// back the port that deej holds
func (j *flashJob) start(e *flashEnv, req flashRequest, pause, resume func()) error {
	board, image, err := e.prepare(req)
	if err != nil {
		return err
	}
	spec := flashSpec{req: req, kind: "flash", board: board, plan: flashPlan{image: image}}
	if !req.NoBackup {
		spec.plan.save = e.backupSaver(board, req.Port, j.prog)
		pins, _ := checkPins(board, req.Sliders, req.Pins) // prepare checked them
		spec.plan.check = pinsChecker(board, pins, req.AllowPinChange, j.prog)
	}
	return j.startSpec(e, spec, pause, resume)
}

// startSpec runs a job in the background, when no other job runs
func (j *flashJob) startSpec(e *flashEnv, spec flashSpec, pause, resume func()) error {
	j.mu.Lock()
	if j.busy {
		j.mu.Unlock()
		return fmt.Errorf("Another program job is running")
	}
	j.busy = true
	ctx, cancel := context.WithTimeout(context.Background(), flashTotalTimeout)
	j.cancel = cancel
	j.prog.beginKind(spec.req, spec.kind)
	onFlashed := j.onFlashed // read under the lock: a new request may replace it
	j.mu.Unlock()

	go func() {
		defer func() {
			recover() // a panic in resume must not stop deej
			cancel()
			j.mu.Lock()
			j.busy = false
			j.mu.Unlock()
		}()
		paused := false
		err := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("Unexpected error: %v", r)
				}
			}()
			j.prog.set("Freeing the port", 1)
			pause()
			paused = true
			return e.run(ctx, spec.board, spec.req.Port, spec.plan, j.prog)
		}()
		// show the result now: resume can take long (it looks for the board on all ports).
		// the job stays busy until resume returns, so no other job takes the port meanwhile
		j.prog.finish(err)
		if err == nil && spec.kind == "flash" && onFlashed != nil {
			onFlashed(spec.req)
		}
		if j.logger != nil {
			st := j.prog.snapshot()
			j.logger.Infow("Board job finished", "kind", st.Kind, "board", st.Board, "port", st.Port,
				"state", st.State, "phase", st.Phase, "percent", st.Percent, "error", st.Error)
		}
		if paused {
			resume()
		}
	}()
	return nil
}

func (j *flashJob) stop() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.busy && j.cancel != nil {
		j.cancel()
	}
}
