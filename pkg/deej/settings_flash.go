package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// endpoints that program a board with the deej firmware

func (s *settingsServer) registerFlashRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/flash/boards", s.api(s.handleFlashBoards))
	mux.HandleFunc("/api/flash/start", s.api(s.handleFlashStart))
	mux.HandleFunc("/api/flash/status", s.api(s.handleFlashStatus))
	mux.HandleFunc("/api/flash/cancel", s.api(s.handleFlashCancel))
}

type flashBoardInfo struct {
	flashBoard
	Sliders []int `json:"sliders"` // slider counts that have firmware
}

type flashPortInfo struct {
	PortInfo
	Guess string `json:"guess"`
}

func (s *settingsServer) handleFlashBoards(r *http.Request) (interface{}, error) {
	boards := make([]flashBoardInfo, 0, len(flashBoards))
	for _, b := range flashBoards {
		boards = append(boards, flashBoardInfo{b, firmwareSliders(firmwareFS, b.ID)})
	}
	ports := []flashPortInfo{}
	list, err := ListSerialPorts()
	if err != nil {
		return nil, fmt.Errorf("Cannot read the port list: %w", err)
	}
	for _, p := range list {
		ports = append(ports, flashPortInfo{p, guessFlashBoard(p.VID, p.PID)})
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
