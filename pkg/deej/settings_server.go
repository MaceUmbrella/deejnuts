package deej

import (
	"crypto/rand"
	"crypto/sha256"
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
	"time"

	ps "github.com/mitchellh/go-ps"
	"github.com/omriharel/deej/pkg/deej/icon"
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
	theFlashJob.logger = d.logger.Named("flash")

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
	mux.HandleFunc("/api/setup", s.api(s.handleSetup))
	mux.HandleFunc("/api/setup/read", s.api(s.handleSetupRead))
	mux.HandleFunc("/api/setup/finish", s.api(s.handleSetupFinish))
	mux.HandleFunc("/api/setup/skip", s.api(s.handleSetupSkip))
	mux.HandleFunc("/api/undo", s.api(s.handleUndo))
	mux.HandleFunc("/api/autostart", s.api(s.handleAutostart))
	mux.HandleFunc("/api/rescan", s.api(s.handleRescan))
	mux.HandleFunc("/api/classify", s.api(s.handleClassify))
	mux.HandleFunc("/api/show", s.api(s.handleShow))
	mux.HandleFunc("/api/choice", s.api(s.handleChoice))
	mux.HandleFunc("/api/quick", s.api(s.handleQuick))
	mux.HandleFunc("/api/overlay-preview", s.api(s.handleOverlayPreview))
	mux.HandleFunc("/api/monitors", s.api(s.handleMonitors))
	mux.HandleFunc("/api/uninstall", s.api(s.handleUninstall))
	mux.HandleFunc("/api/health", s.api(s.handleHealth))
	mux.HandleFunc("/api/virtual", s.api(s.handleVirtual))
	mux.HandleFunc("/api/backup", s.api(s.handleBackup))
	mux.HandleFunc("/api/import", s.api(s.handleImport))
	mux.HandleFunc("/api/import-deej", s.api(s.handleImportDeej))
	mux.HandleFunc("/api/update-check", s.api(s.handleUpdateCheck))
	mux.HandleFunc("/api/update-install", s.api(s.handleUpdateInstall))
	mux.HandleFunc("/api/open-folder", s.api(s.handleOpenFolder))
	mux.HandleFunc("/api/open-url", s.api(s.handleOpenURL))
	mux.HandleFunc("/api/update-skip", s.api(s.handleUpdateSkip))
	mux.HandleFunc("/api/reset", s.api(s.handleReset))
	mux.HandleFunc("/api/ui-state", s.api(s.handleUIState))
	mux.HandleFunc("/api/app-icon", s.handleAppIcon)
	mux.HandleFunc("/api/menu", s.api(s.handleMenu))
	mux.HandleFunc("/api/diagnostics", s.api(s.handleDiagnostics))
	mux.HandleFunc("/api/outputs", s.api(s.handleOutputs))
	mux.HandleFunc("/api/outputs/switch", s.api(s.handleOutputSwitch))
	mux.HandleFunc("/api/inputs", s.api(s.handleInputs))
	mux.HandleFunc("/api/integrations", s.api(s.handleIntegrations))
	mux.HandleFunc("/api/obs/inputs", s.api(s.handleOBSInputs))
	mux.HandleFunc("/api/modes", s.api(s.handleModes))
	mux.HandleFunc("/api/modes/activate", s.api(s.handleModeActivate))
	mux.HandleFunc("/api/modes/unlock", s.api(s.handleModeUnlock))
	mux.HandleFunc("/favicon.ico", s.handleFavicon)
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

// apiMethods lists the HTTP methods each API path accepts. any other method gets 405
var apiMethods = map[string][]string{
	"/api/state":           {http.MethodGet},
	"/api/live":            {http.MethodGet},
	"/api/processes":       {http.MethodGet},
	"/api/ports":           {http.MethodGet},
	"/api/detect":          {http.MethodPost},
	"/api/save":            {http.MethodPost},
	"/api/setup":           {http.MethodGet},
	"/api/setup/read":      {http.MethodPost},
	"/api/setup/finish":    {http.MethodPost},
	"/api/setup/skip":      {http.MethodPost},
	"/api/undo":            {http.MethodPost},
	"/api/autostart":       {http.MethodGet},
	"/api/rescan":          {http.MethodPost},
	"/api/classify":        {http.MethodPost},
	"/api/show":            {http.MethodPost},
	"/api/choice":          {http.MethodPost},
	"/api/quick":           {http.MethodPost},
	"/api/overlay-preview": {http.MethodPost},
	"/api/monitors":        {http.MethodGet},
	"/api/uninstall":       {http.MethodPost},
	"/api/health":          {http.MethodGet},
	"/api/virtual":         {http.MethodPost},
	"/api/backup":          {http.MethodPost},
	"/api/import":          {http.MethodPost},
	"/api/import-deej":     {http.MethodPost},
	"/api/update-check":    {http.MethodGet, http.MethodPost},
	"/api/update-install":  {http.MethodPost},
	"/api/open-folder":     {http.MethodPost},
	"/api/open-url":        {http.MethodPost},
	"/api/update-skip":     {http.MethodPost},
	"/api/reset":           {http.MethodPost},
	"/api/ui-state":        {http.MethodGet, http.MethodPost},
	"/api/menu":            {http.MethodPost},
	"/api/diagnostics":     {http.MethodGet},
	"/api/outputs":         {http.MethodGet},
	"/api/outputs/switch":  {http.MethodPost},
	"/api/inputs":          {http.MethodGet},
	"/api/integrations":    {http.MethodGet},
	"/api/obs/inputs":      {http.MethodGet},
	"/api/modes":           {http.MethodGet},
	"/api/modes/activate":  {http.MethodPost},
	"/api/modes/unlock":    {http.MethodPost},
	"/api/flash/boards":    {http.MethodGet},
	"/api/flash/start":     {http.MethodPost},
	"/api/flash/status":    {http.MethodGet},
	"/api/flash/cancel":    {http.MethodPost},
	"/api/flash/backup":    {http.MethodPost},
	"/api/flash/backups":   {http.MethodGet},
	"/api/flash/restore":   {http.MethodPost},
	"/api/flash/custom":    {http.MethodPost},
}

// maxAPIBody is the largest request body most endpoints read. import has its own, bigger limit
const maxAPIBody = 1 << 20

// api wraps a handler with the token check, the method check, a body size limit and JSON encoding
func (s *settingsServer) api(handler func(r *http.Request) (interface{}, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// a custom header can't be sent cross-origin without a preflight we never answer
		if r.Header.Get("X-Deej-Token") != s.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")

		if allowed, ok := apiMethods[r.URL.Path]; ok && !methodAllowed(allowed, r.Method) {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			w.WriteHeader(http.StatusMethodNotAllowed)
			json.NewEncoder(w).Encode(map[string]string{"error": "use " + strings.Join(allowed, " or ")})
			return
		}

		if r.URL.Path == "/api/flash/custom" {
			r.Body = http.MaxBytesReader(w, r.Body, maxCustomHex+1024) // the handler applies the exact limit
		} else if r.URL.Path != "/api/import" {
			r.Body = http.MaxBytesReader(w, r.Body, maxAPIBody)
		}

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

func methodAllowed(allowed []string, method string) bool {
	for _, m := range allowed {
		if m == method {
			return true
		}
	}
	return false
}

// handleFavicon serves the app icon for the browser tab. it needs no token
func (s *settingsServer) handleFavicon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, contentType := logoPNG(icon.DeejLogo), "image/png"
	if data == nil {
		data, contentType = icon.DeejLogo, "image/x-icon"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(data)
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

	SmoothingPresets []smoothingPreset `json:"smoothingPresets"`
	CanUndo          bool              `json:"canUndo"` // a copy from before the last save exists
	SetupDone        bool              `json:"setupDone"`

	SystemLook string `json:"systemLook"` // the look that "auto" takes on this system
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
	Mode            modeLive            `json:"mode"`
	Levels          []float64           `json:"levels,omitempty"` // sound level of each slider, only with ?levels=1
}

func (s *settingsServer) handleState(r *http.Request) (interface{}, error) {
	autostart, err := AutostartEnabled()
	if err != nil {
		s.logger.Debugw("Couldn't read autostart state", "error", err)
	}

	apps, devices := s.deej.sessions.audioTargets()

	platform := runtime.GOOS

	cfg := s.deej.config.Editable()
	cfg.Appearance.AccentResolved = cfg.Appearance.accentHex()

	return settingsState{
		Config:       cfg,
		SystemLook:   systemLook(),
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

		SmoothingPresets: smoothingPresets,
		CanUndo:          s.deej.config.CanUndo(),
		SetupDone:        setupDone(),
	}, nil
}

func (s *settingsServer) handleLive(r *http.Request) (interface{}, error) {
	approved, ignored := s.deej.sessions.choices.snapshot()
	activeMode, modeLocked := s.deej.modes.State()

	status := s.deej.serial.Status()

	// the meters are read only for windows that show them
	var levels []float64
	if r.URL.Query().Get("levels") == "1" {
		levels = s.deej.sessions.sliderLevels(len(status.Values))
	}

	return liveState{
		Mode:            modeLive{Active: activeMode, Locked: modeLocked},
		SerialStatus:    status,
		Levels:          levels,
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

// maxClassifyNames is the most app names one classify call accepts
const maxClassifyNames = 500

// handleClassify returns the category of each given app name, for the settings window's suggestions
func (s *settingsServer) handleClassify(r *http.Request) (interface{}, error) {
	var names []string
	if err := json.NewDecoder(r.Body).Decode(&names); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if len(names) > maxClassifyNames {
		return nil, fmt.Errorf("too many app names (the limit is %d)", maxClassifyNames)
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
	// optional body {"page": "connection"}: open on that page (an empty body is fine)
	var req struct {
		Page string `json:"page"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Page != "" {
		go s.deej.OpenSettingsPage(req.Page)
	} else {
		go s.deej.OpenSettings()
	}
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

	if err := validateEditableConfig(&req.Config); err != nil {
		return nil, err
	}

	if err := s.applyConfig(req.Config, req.Autostart); err != nil {
		return nil, err
	}

	s.logger.Info("Saved settings from the settings window")

	return map[string]bool{"ok": true}, nil
}

// applyConfig saves the config, waits for the reload and sets start with Windows. the caller validated it
func (s *settingsServer) applyConfig(ec EditableConfig, autostart bool) error {
	hashBefore := configFileHash()

	if err := s.deej.config.Save(ec); err != nil {
		return err
	}

	// the file watcher reloads the config about 300 ms after the write: wait for it, so a state
	// request right after this call shows the new values
	s.waitForConfigReload(hashBefore)

	if current, _ := AutostartEnabled(); current != autostart {
		if err := SetAutostart(autostart); err != nil {
			return fmt.Errorf("config saved, but changing start with Windows failed: %w", err)
		}
	}
	return nil
}

// handleUndo puts back config.yaml as it was before the last save (one level, no redo)
func (s *settingsServer) handleUndo(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}

	hashBefore := configFileHash()
	if err := s.deej.config.Undo(); err != nil {
		return nil, err
	}
	s.waitForConfigReload(hashBefore)

	s.logger.Info("Undid the last save from the settings window")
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

// configFileHash is the hash of config.yaml as it is on disk now (zero if it can't be read)
func configFileHash() [32]byte {
	raw, err := os.ReadFile(userConfigFilepath)
	if err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(raw)
}

// waitForConfigReload waits (at most 2 s) until the config in memory comes from the file now on
// disk. it returns at once when the save changed nothing
func (s *settingsServer) waitForConfigReload(hashBefore [32]byte) {
	hashNow := configFileHash()
	if hashNow == hashBefore {
		return
	}
	cc := s.deej.config
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cc.reloadLock.Lock()
		loaded := cc.loadedHash
		cc.reloadLock.Unlock()
		if loaded == hashNow {
			// the hash is stored a little before the values are read in
			time.Sleep(100 * time.Millisecond)
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// allowedBaudRates are the serial speeds deej accepts
var allowedBaudRates = []int{300, 600, 1200, 2400, 4800, 9600, 14400, 19200, 28800, 38400, 57600,
	115200, 230400, 250000, 500000, 1000000, 2000000}

func validBaudRate(rate int) bool {
	for _, r := range allowedBaudRates {
		if r == rate {
			return true
		}
	}
	return false
}

const maxSliders = 64

// validateEditableConfig checks the values from the settings window before they are stored.
// it changes values only where a clamp is harmless (the session refresh time)
func validateEditableConfig(ec *EditableConfig) error {
	if len(ec.Sliders) == 0 {
		return fmt.Errorf("Add at least one slider.")
	}
	if len(ec.Sliders) > maxSliders {
		return fmt.Errorf("There can be at most %d sliders.", maxSliders)
	}
	if !validBaudRate(ec.BaudRate) {
		return fmt.Errorf("That baud rate is not valid. Use a standard speed, for example 9600 or 115200.")
	}
	if pause := strings.TrimSpace(ec.Hotkeys.Pause); pause != "" {
		if !validHotkey(pause) {
			return fmt.Errorf("The pause hotkey is not valid. Use modifier keys and one key, for example ctrl+shift+p.")
		}
	}
	if sw := strings.TrimSpace(ec.Hotkeys.SwitchOutput); sw != "" {
		if !validHotkey(sw) {
			return fmt.Errorf("The shortcut for the sound output is not valid. Use modifier keys and one key, for example ctrl+shift+o.")
		}
		if sw == strings.ToLower(strings.TrimSpace(ec.Hotkeys.Pause)) {
			return fmt.Errorf("The pause shortcut and the sound output shortcut must be different.")
		}
	}
	if mm := strings.TrimSpace(ec.Hotkeys.MicMute); mm != "" {
		if !validHotkey(mm) {
			return fmt.Errorf("The shortcut for the microphone is not valid. Use modifier keys and one key, for example ctrl+shift+m.")
		}
		if k := strings.ToLower(mm); k == strings.ToLower(strings.TrimSpace(ec.Hotkeys.Pause)) || k == strings.ToLower(strings.TrimSpace(ec.Hotkeys.SwitchOutput)) {
			return fmt.Errorf("The microphone shortcut must be different from the other shortcuts.")
		}
	}
	if err := validateNewShortcuts(ec); err != nil {
		return err
	}
	for _, nm := range []struct{ shortcut, what string }{{ec.Hotkeys.NextMode, "next mode"}, {ec.Hotkeys.PreviousMode, "previous mode"}} {
		if s := strings.TrimSpace(nm.shortcut); s != "" && !validHotkey(s) {
			return fmt.Errorf("The %s shortcut is not valid. Use modifier keys and one key, for example ctrl+alt+n.", nm.what)
		}
	}
	switch ec.Hotkeys.SliderStart {
	case "", sliderStartCurrent, sliderStartRemember, sliderStartFull:
	default:
		return fmt.Errorf("When deej starts: choose current, remember or full.")
	}
	if !validBoardLights(ec.BoardLights) {
		return fmt.Errorf("The board lights setting is not valid. Use normal, off, modes or activity.")
	}
	ec.BoardLights = normalizeBoardLights(ec.BoardLights)
	ec.AudioOutput.Devices = cleanDeviceNames(ec.AudioOutput.Devices)
	ec.AudioOutput.AppDevices = cleanAppDevices(ec.AudioOutput.AppDevices)
	ec.SessionRefreshInterval = clampInt(ec.SessionRefreshInterval, 0, 3600)
	if err := validateModes(ec); err != nil {
		return err
	}
	if err := validateOBS(ec); err != nil {
		return err
	}
	return validateOutputs(ec)
}
