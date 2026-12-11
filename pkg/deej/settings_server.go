package deej

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	ps "github.com/mitchellh/go-ps"
	"go.uber.org/zap"
)

//go:embed settings/*
var settingsAssets embed.FS

// settingsServer serves the settings window's page and its small JSON API on localhost.
// every API call must carry a random per-run token, so other local pages can't use it
type settingsServer struct {
	deej   *Deej
	logger *zap.SugaredLogger

	token    string
	url      string
	listener net.Listener

	detectLock sync.Mutex
}

// processes that never play audio and only clutter the app picker
var hiddenProcesses = map[string]bool{
	"system": true, "system idle process": true, "registry": true, "smss.exe": true, "csrss.exe": true,
	"wininit.exe": true, "winlogon.exe": true, "services.exe": true, "lsass.exe": true, "svchost.exe": true,
	"fontdrvhost.exe": true, "dwm.exe": true, "memory compression": true, "spoolsv.exe": true,
	"conhost.exe": true, "dllhost.exe": true, "sihost.exe": true, "taskhostw.exe": true, "ctfmon.exe": true,
	"runtimebroker.exe": true, "searchindexer.exe": true, "searchhost.exe": true, "searchapp.exe": true,
	"startmenuexperiencehost.exe": true, "shellexperiencehost.exe": true, "textinputhost.exe": true,
	"securityhealthservice.exe": true, "securityhealthsystray.exe": true, "msmpeng.exe": true,
	"nissrv.exe": true, "wmiprvse.exe": true, "audiodg.exe": true, "lsaiso.exe": true,
	"sgrmbroker.exe": true, "wudfhost.exe": true, "dashost.exe": true, "smartscreen.exe": true,
	"applicationframehost.exe": true, "systemsettings.exe": true, "lockapp.exe": true,
	"usocoreworker.exe": true, "mousocoreworker.exe": true, "msedgewebview2.exe": true,
	"backgroundtaskhost.exe": true, "compattelrunner.exe": true, "unsecapp.exe": true,
	"aggregatorhost.exe": true, "searchprotocolhost.exe": true, "searchfilterhost.exe": true,
	"crashpad_handler.exe": true, "wlanext.exe": true, "igfxem.exe": true, "presentationfontcache.exe": true,
}

func newSettingsServer(d *Deej) (*settingsServer, error) {
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen on localhost: %w", err)
	}

	s := &settingsServer{
		deej:     d,
		logger:   d.logger.Named("settings"),
		token:    hex.EncodeToString(tokenBytes),
		listener: listener,
	}
	s.url = fmt.Sprintf("http://%s/?token=%s", listener.Addr().String(), s.token)
	onSettingsWindowClosed = s.showTrayHintOnce

	static, err := fs.Sub(settingsAssets, "settings")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(static)))
	mux.HandleFunc("/api/state", s.api(s.handleState))
	mux.HandleFunc("/api/live", s.api(s.handleLive))
	mux.HandleFunc("/api/processes", s.api(s.handleProcesses))
	mux.HandleFunc("/api/ports", s.api(s.handlePorts))
	mux.HandleFunc("/api/detect", s.api(s.handleDetect))
	mux.HandleFunc("/api/save", s.api(s.handleSave))
	mux.HandleFunc("/api/autostart", s.api(s.handleAutostart))
	mux.HandleFunc("/api/rescan", s.api(s.handleRescan))
	mux.HandleFunc("/api/classify", s.api(s.handleClassify))
	mux.HandleFunc("/api/show", s.api(s.handleShow))
	mux.HandleFunc("/api/choice", s.api(s.handleChoice))
	mux.HandleFunc("/api/quick", s.api(s.handleQuick))
	mux.HandleFunc("/api/overlay-preview", s.api(s.handleOverlayPreview))
	mux.HandleFunc("/api/uninstall", s.api(s.handleUninstall))
	mux.HandleFunc("/api/health", s.api(s.handleHealth))
	mux.HandleFunc("/api/virtual", s.api(s.handleVirtual))
	mux.HandleFunc("/api/backup", s.api(s.handleBackup))
	mux.HandleFunc("/api/import", s.api(s.handleImport))
	mux.HandleFunc("/api/update-check", s.api(s.handleUpdateCheck))
	mux.HandleFunc("/api/update-install", s.api(s.handleUpdateInstall))
	mux.HandleFunc("/api/open-folder", s.api(s.handleOpenFolder))
	mux.HandleFunc("/api/open-url", s.api(s.handleOpenURL))
	mux.HandleFunc("/api/update-skip", s.api(s.handleUpdateSkip))
	mux.HandleFunc("/api/reset", s.api(s.handleReset))
	mux.HandleFunc("/api/ui-state", s.api(s.handleUIState))
	mux.HandleFunc("/api/app-icon", s.handleAppIcon)
	mux.HandleFunc("/api/menu", s.api(s.handleMenu))
	s.registerFlashRoutes(mux)

	go func() {
		if err := http.Serve(listener, mux); err != nil {
			s.logger.Debugw("Settings server stopped", "error", err)
		}
	}()

	s.logger.Debugw("Settings server listening", "addr", listener.Addr().String())

	return s, nil
}

// pageURL returns the address of one of the settings pages, with the access token
func (s *settingsServer) pageURL(page string) string {
	return fmt.Sprintf("http://%s/%s?token=%s", s.listener.Addr().String(), page, s.token)
}

// api wraps a handler with the token check and JSON encoding
func (s *settingsServer) api(handler func(r *http.Request) (interface{}, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// a custom header can't be sent cross-origin without a preflight we never answer
		if r.Header.Get("X-Deej-Token") != s.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")

		result, err := handler(r)
		if err != nil {
			s.logger.Warnw("Settings API call failed", "path", r.URL.Path, "error", err)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		json.NewEncoder(w).Encode(result)
	}
}

type settingsState struct {
	Config       EditableConfig `json:"config"`
	Serial       SerialStatus   `json:"serial"`
	Autostart    bool           `json:"autostart"`
	Platform     string         `json:"platform"`
	Version      string         `json:"version"`
	AudioApps    []string       `json:"audioApps"`
	AudioDevices []string       `json:"audioDevices"`
	Categories   []CategoryInfo `json:"categories"`
	ConfigDir    string         `json:"configDir"`
	Installed    bool           `json:"installed"`
	VersionTag   string         `json:"versionTag"`
	UpdateRepo   string         `json:"updateRepo"`
	Update       UpdateInfo     `json:"update"`
	Downloads    string         `json:"downloads"`
	SliderKeys   [][4]string    `json:"sliderKeys"` // keyboard columns, e.g. "1qaz"
}

type liveState struct {
	SerialStatus
	CategoryMatches map[string][]string `json:"categoryMatches"`
	Pending         []PendingApp        `json:"pending"`
	Approved        map[string]string   `json:"approved"`
	Ignored         map[string]string   `json:"ignored"`
	Paused          bool                `json:"paused"`
	Testing         bool                `json:"testing"`
	HotkeyFailures  []string            `json:"hotkeyFailures"`
}

func (s *settingsServer) handleState(r *http.Request) (interface{}, error) {
	autostart, err := AutostartEnabled()
	if err != nil {
		s.logger.Debugw("Couldn't read autostart state", "error", err)
	}

	apps, devices := s.deej.sessions.audioTargets()

	platform := runtime.GOOS

	return settingsState{
		Config:       s.deej.config.Editable(),
		Serial:       s.deej.serial.Status(),
		Autostart:    autostart,
		Platform:     platform,
		Version:      s.deej.version,
		AudioApps:    apps,
		AudioDevices: devices,
		Categories:   allCategories,
		ConfigDir:    configDir(),
		Installed:    uninstallerPath() != "",
		VersionTag:   s.deej.versionTag,
		UpdateRepo:   UpdateRepo,
		Update:       s.deej.LastUpdateCheck(),
		Downloads:    downloadsDir(),
		SliderKeys:   keyboardSliderColumns,
	}, nil
}

func (s *settingsServer) handleLive(r *http.Request) (interface{}, error) {
	approved, ignored := s.deej.sessions.choices.snapshot()

	return liveState{
		SerialStatus:    s.deej.serial.Status(),
		CategoryMatches: s.deej.sessions.CategoryMatches(),
		Pending:         s.deej.sessions.PendingApps(),
		Approved:        approved,
		Ignored:         ignored,
		Paused:          s.deej.paused.Load(),
		Testing:         s.deej.Testing(),
		HotkeyFailures:  HotkeyFailures(),
	}, nil
}

type choiceRequest struct {
	App      string `json:"app"`
	Category string `json:"category"`
	Action   string `json:"action"` // add, ignore or reset
}

// handleChoice records the user's answer about a category app
func (s *settingsServer) handleChoice(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	var req choiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}

	app := strings.ToLower(strings.TrimSpace(req.App))
	if app == "" || !isCategory(req.Category) {
		return nil, fmt.Errorf("unknown app or category")
	}
	switch req.Action {
	case "add", "ignore", "reset":
	default:
		return nil, fmt.Errorf("unknown action %q", req.Action)
	}

	s.deej.sessions.choices.decide(app, req.Category, req.Action)
	s.logger.Infow("Recorded app choice", "app", app, "category", req.Category, "action", req.Action)

	return map[string]bool{"ok": true}, nil
}

// handleClassify returns the category of each given app name, for the settings window's suggestions
func (s *settingsServer) handleClassify(r *http.Request) (interface{}, error) {
	var names []string
	if err := json.NewDecoder(r.Body).Decode(&names); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}

	result := map[string]string{}
	for _, name := range names {
		category := s.deej.sessions.categoryOf(strings.ToLower(name))
		if category == "" {
			category = classifyApp(name, "")
		}
		result[name] = category
	}
	return result, nil
}

// handleShow is how a second launch of deej (e.g. the "deej Settings" shortcut) asks this one
// to open its settings window
func (s *settingsServer) handleShow(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	go s.deej.OpenSettings()
	return map[string]bool{"ok": true}, nil
}

type processEntry struct {
	Name     string `json:"name"`
	HasAudio bool   `json:"hasAudio"`
	Category string `json:"category"`
}

func (s *settingsServer) handleProcesses(r *http.Request) (interface{}, error) {
	// make sure apps that started playing audio since the last scan are marked
	if r.URL.Query().Get("rescan") == "1" {
		s.deej.sessions.refreshSessions(false)
	}

	apps, _ := s.deej.sessions.audioTargets()
	withAudio := map[string]bool{}
	for _, a := range apps {
		withAudio[strings.ToLower(a)] = true
	}

	procs, err := ps.Processes()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}

	seen := map[string]bool{}
	entries := []processEntry{}

	add := func(name string, pid int) {
		lower := strings.ToLower(name)
		if name == "" || seen[lower] || hiddenProcesses[lower] {
			return
		}
		seen[lower] = true

		category := s.deej.sessions.categoryOf(lower)
		if category == "" {
			path := ""
			if pid > 0 {
				path = processPathByPID(uint32(pid))
			}
			category = classifyApp(name, path)
		}

		entries = append(entries, processEntry{Name: name, HasAudio: withAudio[lower], Category: category})
	}

	for _, p := range procs {
		name := p.Executable()
		if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
			continue
		}
		add(name, p.Pid())
	}

	// audio sessions whose process name we didn't see (rare, but keeps them pickable)
	for _, a := range apps {
		add(a, 0)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].HasAudio != entries[j].HasAudio {
			return entries[i].HasAudio
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	return entries, nil
}

func (s *settingsServer) handlePorts(r *http.Request) (interface{}, error) {
	return ListSerialPorts()
}

// handleDetect frees the port deej is using, listens on every port and reports which ones send slider data
func (s *settingsServer) handleDetect(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	if !s.detectLock.TryLock() {
		return nil, fmt.Errorf("a detection is already running")
	}
	defer s.detectLock.Unlock()

	baudRates := []int{s.deej.config.ConnectionInfo.BaudRate}
	for _, b := range []int{9600, 115200} {
		if b != baudRates[0] {
			baudRates = append(baudRates, b)
		}
	}

	s.deej.serial.Pause()
	defer s.deej.serial.Resume()

	return DetectDeejPorts(baudRates)
}

type saveRequest struct {
	Config    EditableConfig `json:"config"`
	Autostart bool           `json:"autostart"`
}

func (s *settingsServer) handleSave(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	var req saveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}

	if err := s.deej.config.Save(req.Config); err != nil {
		return nil, err
	}

	if current, _ := AutostartEnabled(); current != req.Autostart {
		if err := SetAutostart(req.Autostart); err != nil {
			return nil, fmt.Errorf("config saved, but changing start with Windows failed: %w", err)
		}
	}

	s.logger.Info("Saved settings from the settings window")

	return map[string]bool{"ok": true}, nil
}

func (s *settingsServer) handleAutostart(r *http.Request) (interface{}, error) {
	enabled, err := AutostartEnabled()
	return map[string]bool{"enabled": enabled}, err
}

func (s *settingsServer) handleRescan(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	s.deej.sessions.refreshSessions(true)
	return map[string]bool{"ok": true}, nil
}

// onSettingsWindowClosed runs on the window's thread after the settings window closed
var onSettingsWindowClosed func()

var trayHintFile = filepath.Join(logDirectory, "tray-hint-shown")

// showTrayHintOnce tells the user, the first time the settings window closes, that deej is still on
func (s *settingsServer) showTrayHintOnce() {
	if _, err := os.Stat(trayHintFile); err == nil {
		return
	}
	// with notifications off the hint does not show: keep it for a later close
	if !s.deej.config.Notifications {
		return
	}
	writeLogText(trayHintFile, "shown")
	// the toast can take a moment: do not hold up the window thread
	go s.deej.notifier.Notify("deej nuts is still on", "It runs in the system tray. Click the tray icon to open it.")
}
