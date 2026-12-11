package deej

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// benchServer builds a settings server value (no listener) with a small but realistic setup:
// 5 sliders, 12 audio sessions, 3 modes. Nothing touches the disk, audio or serial ports.
func benchServer() *settingsServer {
	cfg := &CanonicalConfig{SliderMapping: newSliderMap(), NoiseReductionLevel: "default", userConfig: viper.New(), internalConfig: viper.New()}
	cfg.userConfig.Set(configKeySliderMapping, map[string][]string{"0": {"master"}, "1": {"chrome.exe"}})
	cfg.SliderMapping.set(0, []string{"master"})
	cfg.SliderMapping.set(1, []string{"chrome.exe", "firefox.exe"})
	cfg.SliderMapping.set(2, []string{"deej.music"})
	cfg.SliderMapping.set(3, []string{"deej.games"})
	cfg.SliderMapping.set(4, []string{"mic"})
	cfg.Modes = []Mode{{Name: "Gaming", Apps: []string{"game.exe"}}, {Name: "Work", Apps: []string{"teams.exe"}}}

	d := &Deej{logger: zap.NewNop().Sugar(), config: cfg, version: "bench"}
	sio := &SerialIO{deej: d}
	sio.liveValues = []float32{0.1, 0.2, 0.3, 0.4, 0.5}
	d.serial = sio

	sm := &sessionMap{
		deej:       d,
		logger:     zap.NewNop().Sugar(),
		m:          map[string][]Session{},
		lock:       &sync.Mutex{},
		categories: map[string]string{},
		choices:    &appChoices{Approved: map[string]string{}, Ignored: map[string]string{}},
	}
	for i := 0; i < 12; i++ {
		key := fmt.Sprintf("app%d.exe", i)
		sm.m[key] = nil
		sm.categories[key] = []string{"music", "games", "browsers", ""}[i%4]
	}
	sm.m[masterSessionName] = nil
	d.sessions = sm
	d.modes = &modeManager{d: d, active: defaultModeName, sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{}}

	return &settingsServer{deej: d, logger: zap.NewNop().Sugar(), token: "t"}
}

func benchAPI(b *testing.B, path string, h func(*settingsServer, *http.Request) (interface{}, error)) {
	s := benchServer()
	handler := s.api(func(r *http.Request) (interface{}, error) { return h(s, r) })
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Deej-Token", "t")
	w := &discardWriter{h: http.Header{}}
	handler(w, req)
	b.SetBytes(int64(w.n))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.n = 0
		handler(w, req)
	}
}

type discardWriter struct {
	h http.Header
	n int
}

func (w *discardWriter) Header() http.Header         { return w.h }
func (w *discardWriter) WriteHeader(int)             {}
func (w *discardWriter) Write(p []byte) (int, error) { w.n += len(p); return len(p), nil }

var _ io.Writer = (*discardWriter)(nil)

func BenchmarkAPILive(b *testing.B)  { benchAPI(b, "/api/live", (*settingsServer).handleLive) }
func BenchmarkAPIState(b *testing.B) { benchAPI(b, "/api/state", (*settingsServer).handleState) }

func TestAPILiveJSON(t *testing.T) {
	s := benchServer()
	v, err := s.handleLive(httptest.NewRequest(http.MethodGet, "/api/live", nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(v); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkAutoSwitchDecision(b *testing.B) {
	modes := []Mode{{Name: "Gaming", Apps: []string{"game.exe", "game2.exe"}}, {Name: "Work", Apps: []string{"teams.exe"}}}
	running := map[string]bool{"chrome.exe": true, "teams.exe": true, "explorer.exe": true}
	focused := []string{"Chrome.exe"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		autoSwitchDecision(modes, "Work", false, focused, running)
		modeRunning(modes[0], running, focused)
	}
}

// BenchmarkRunningProcesses reads the real process list (read-only)
func BenchmarkRunningProcesses(b *testing.B) {
	mm := &modeManager{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		mm.running = nil
		mm.runningProcesses()
	}
}
