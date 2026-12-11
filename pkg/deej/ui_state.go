package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// ui_state.json keeps small bits of window state, like which quick popup sections are collapsed.
// the pages can't use localStorage for this: their address (and so their storage) changes with the
// settings server's random port on every run
const uiStateFile = "ui_state.json"

// at most this many keys, so a misbehaving page can't grow the file without end
const uiStateMaxKeys = 64

// the saved file may not grow past this many bytes in total
const uiStateMaxBytes = 256 << 10

var uiStateLock sync.Mutex

func uiStatePath() string {
	return filepath.Join(logDirectory, uiStateFile)
}

func readUIState() map[string]json.RawMessage {
	state := map[string]json.RawMessage{}
	if data, err := os.ReadFile(uiStatePath()); err == nil {
		json.Unmarshal(data, &state)
	}
	return state
}

// handleUIState returns the saved UI state (GET) or sets one key of it (POST {key, value})
func (s *settingsServer) handleUIState(r *http.Request) (interface{}, error) {
	uiStateLock.Lock()
	defer uiStateLock.Unlock()

	state := readUIState()
	if r.Method != http.MethodPost {
		return state, nil
	}

	var req struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16<<10)).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if req.Key == "" || len(req.Key) > 64 {
		return nil, fmt.Errorf("bad key")
	}
	if _, exists := state[req.Key]; !exists && len(state) >= uiStateMaxKeys {
		return nil, fmt.Errorf("too many keys")
	}

	state[req.Key] = req.Value
	data, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	if len(data) > uiStateMaxBytes {
		return nil, fmt.Errorf("The saved window state is too big.")
	}
	if err := os.MkdirAll(logDirectory, 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(uiStatePath(), data, 0644); err != nil {
		return nil, fmt.Errorf("save window state: %w", err)
	}

	return map[string]bool{"ok": true}, nil
}
