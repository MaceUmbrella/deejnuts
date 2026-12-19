package deej

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// endpoints that program a board with the deej firmware

func (s *settingsServer) registerFlashRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/flash/boards", s.api(s.handleFlashBoards))
	mux.HandleFunc("/api/flash/start", s.api(s.handleFlashStart))
	mux.HandleFunc("/api/flash/status", s.api(s.handleFlashStatus))
	mux.HandleFunc("/api/flash/cancel", s.api(s.handleFlashCancel))
	mux.HandleFunc("/api/flash/backup", s.api(s.handleFlashBackup))
	mux.HandleFunc("/api/flash/backups", s.api(s.handleFlashBackups))
	mux.HandleFunc("/api/flash/restore", s.api(s.handleFlashRestore))
	mux.HandleFunc("/api/flash/custom", s.api(s.handleFlashCustom))
}

// maxCustomHex is the biggest .hex file the custom upload takes
const maxCustomHex = 256 << 10

type flashBoardInfo struct {
	flashBoard
	Sliders []int  `json:"sliders"` // slider counts that have firmware
	Family  string `json:"family"`  // chip signature, as hex text
}

type flashPortInfo struct {
	PortInfo
	Guess      string `json:"guess"`
	Bootloader bool   `json:"bootloader"`
}

func (s *settingsServer) handleFlashBoards(r *http.Request) (interface{}, error) {
	boards := make([]flashBoardInfo, 0, len(flashBoards))
	for _, b := range flashBoards {
		boards = append(boards, flashBoardInfo{b, firmwareSliders(firmwareFS, b.ID), signatureText(b.Signature)})
	}
	ports := []flashPortInfo{}
	list, err := ListSerialPorts()
	if err != nil {
		return nil, fmt.Errorf("Cannot read the port list: %w", err)
	}
	for _, p := range list {
		ports = append(ports, flashPortInfo{p, guessFlashBoard(p.VID, p.PID), isBootloaderPort(p.VID, p.PID)})
	}
	return map[string]interface{}{"boards": boards, "ports": ports, "status": theFlashJob.status()}, nil
}

func (s *settingsServer) handleFlashStart(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var req flashRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	theFlashJob.setOnFlashed(func(req flashRequest) { s.saveFlashedLights(req.Lights) })
	err := theFlashJob.start(defaultFlashEnv(), req, s.deej.serial.Pause, s.deej.serial.Resume)
	if err != nil {
		return nil, err
	}
	return theFlashJob.status(), nil
}

func (s *settingsServer) handleFlashStatus(r *http.Request) (interface{}, error) {
	return theFlashJob.status(), nil
}

func (s *settingsServer) handleFlashCancel(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	theFlashJob.stop()
	return theFlashJob.status(), nil
}

func (s *settingsServer) startSpec(e *flashEnv, spec flashSpec) (interface{}, error) {
	if err := theFlashJob.startSpec(e, spec, s.deej.serial.Pause, s.deej.serial.Resume); err != nil {
		return nil, err
	}
	return theFlashJob.status(), nil
}

// withBackup adds the backup step to a plan, unless the user chose to go on without one
func (e *flashEnv) withBackup(plan flashPlan, board flashBoard, req flashRequest) flashPlan {
	if !req.NoBackup {
		plan.save = e.backupSaver(board, req.Port, theFlashJob.prog)
		plan.check = pinsChecker(board, nil, true, theFlashJob.prog) // only shows the pins
	}
	return plan
}

// POST {port, board}: save a copy of the program on the board, write nothing
func (s *settingsServer) handleFlashBackup(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var req flashRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	board, err := checkBoardPort(req.Board, req.Port)
	if err != nil {
		return nil, err
	}
	e := defaultFlashEnv()
	req.NoBackup = false
	spec := flashSpec{req: req, kind: "backup", board: board, plan: e.withBackup(flashPlan{}, board, req)}
	return s.startSpec(e, spec)
}

func (s *settingsServer) handleFlashBackups(r *http.Request) (interface{}, error) {
	return map[string]interface{}{"backups": listFwBackups(defaultFlashEnv().backupDir())}, nil
}

// POST {port, board, file, force, noBackup}: write a saved backup to the board
func (s *settingsServer) handleFlashRestore(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var req struct {
		flashRequest
		File  string `json:"file"`
		Force bool   `json:"force"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	board, err := checkBoardPort(req.Board, req.Port)
	if err != nil {
		return nil, err
	}
	e := defaultFlashEnv()
	image, err := loadFwBackup(e.backupDir(), req.File, board, req.Force)
	if err != nil {
		return nil, err
	}
	spec := flashSpec{req: req.flashRequest, kind: "restore", board: board, plan: e.withBackup(flashPlan{image: image}, board, req.flashRequest)}
	return s.startSpec(e, spec)
}

// POST ?port=&board=&noBackup=1 with the raw .hex file as the body: write the file to the board
func (s *settingsServer) handleFlashCustom(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	q := r.URL.Query()
	req := flashRequest{Port: q.Get("port"), Board: q.Get("board"), NoBackup: q.Get("noBackup") == "1"}
	board, err := checkBoardPort(req.Board, req.Port)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxCustomHex+1))
	if err != nil || len(raw) > maxCustomHex {
		return nil, fmt.Errorf("The file is too big. The limit is 256 KB")
	}
	image, err := checkImage(raw, board)
	if err != nil {
		return nil, err
	}
	e := defaultFlashEnv()
	spec := flashSpec{req: req, kind: "custom", board: board, plan: e.withBackup(flashPlan{image: image}, board, req)}
	return s.startSpec(e, spec)
}

// saveFlashedLights saves the lights choice of a program flash in the config, so the L command that
// deej sends at every connect matches the program on the board
func (s *settingsServer) saveFlashedLights(lights string) {
	mode := normalizeBoardLights(lights)
	ec := s.deej.config.Editable()
	if ec.BoardLights == mode {
		return
	}
	ec.BoardLights = mode
	if err := s.deej.config.Save(ec); err != nil && s.deej.logger != nil {
		s.deej.logger.Warnw("Could not save the board lights setting", "error", err)
	}
}
