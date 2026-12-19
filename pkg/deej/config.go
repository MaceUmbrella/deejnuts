package deej

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
	"go.uber.org/zap"

	"github.com/omriharel/deej/pkg/deej/util"
)

// CanonicalConfig provides application-wide access to configuration fields,
// as well as loading/file watching logic for deej's configuration file
type CanonicalConfig struct {
	SliderMapping *sliderMap

	ConnectionInfo struct {
		COMPort  string
		BaudRate int
	}

	InvertSliders bool

	NoiseReductionLevel string

	// no board: deej does not look for a board (keyboard sliders and popup faders only)
	NoBoard bool

	// keep retrying the serial connection when the board is missing or unplugged
	AutoReconnect bool

	// when windows starts deej (--autostart), stay in the tray instead of opening the settings window
	StartInTray bool

	// re-scan audio sessions every this many seconds (0 = off)
	SessionRefreshInterval int

	// how sliders that follow a category pick up new apps
	Automations Automations

	// how the settings window and volume popup look
	Appearance Appearance

	// slider response: global curve and deadzone, plus per-slider overrides
	SliderCurve    string
	SliderDeadzone int
	// percent at each end of the mode selector slider that is cut off (0-35)
	ModeSliderEnds int
	SliderOptions  map[int]SliderOption

	// global keyboard shortcuts
	Hotkeys Hotkeys

	// sound output switching
	AudioOutput AudioOutput

	// modes: named sets of changes on top of the normal setup (1.6.0)
	Modes []Mode

	// check GitHub for new versions daily
	UpdateCheck bool

	// show toast notifications (crash messages always show)
	Notifications bool

	// board lights: normal, off or modes (the L light blinks the mode)
	BoardLights string

	// send slider values to other programs, and the OBS link
	Outputs []OutputConfig
	OBS     OBSConfig

	// reload bookkeeping: hash of the file content loaded last, a trailing debounce timer, and the
	// time until which a reload is expected to come from our own Save
	reloadLock    sync.Mutex
	loadLock      sync.Mutex // one Load at a time: viper is not safe for concurrent use
	loadedHash    [32]byte
	reloadTimer   *time.Timer
	ownWriteUntil time.Time

	logger             *zap.SugaredLogger
	notifier           Notifier
	stopWatcherChannel chan bool

	reloadConsumers []chan bool

	userConfig     *viper.Viper
	internalConfig *viper.Viper
}

const (
	userConfigFilepath     = "config.yaml"
	internalConfigFilepath = "preferences.yaml"

	userConfigName     = "config"
	internalConfigName = "preferences"

	userConfigPath = "."

	configType = "yaml"

	configKeySliderMapping       = "slider_mapping"
	configKeyInvertSliders       = "invert_sliders"
	configKeyCOMPort             = "com_port"
	configKeyBaudRate            = "baud_rate"
	configKeyNoiseReductionLevel = "noise_reduction"
	configKeyAutoReconnect       = "auto_reconnect"
	configKeyStartInTray         = "start_in_tray"
	configKeySessionRefresh      = "session_refresh_interval"
	configKeyAutomations         = "automations"
	configKeyNotifications       = "notifications"
	configKeyNoBoard             = "no_board"
	configKeyBoardLights         = "board_lights"

	defaultBaudRate = 9600
)

// has to be defined as a non-constant because we're using path.Join
var internalConfigPath = path.Join(".", logDirectory)

// NewConfig creates a config instance for the deej object and sets up viper instances for deej's config files
func NewConfig(logger *zap.SugaredLogger, notifier Notifier) (*CanonicalConfig, error) {
	logger = logger.Named("config")

	cc := &CanonicalConfig{
		logger:             logger,
		notifier:           notifier,
		reloadConsumers:    []chan bool{},
		stopWatcherChannel: make(chan bool),
	}

	// distinguish between the user-provided config (config.yaml) and the internal config (logs/preferences.yaml)
	userConfig := viper.New()
	userConfig.SetConfigName(userConfigName)
	userConfig.SetConfigType(configType)
	userConfig.AddConfigPath(userConfigPath)

	userConfig.SetDefault(configKeySliderMapping, map[string][]string{})
	userConfig.SetDefault(configKeyInvertSliders, false)
	userConfig.SetDefault(configKeyCOMPort, autoCOMPort)
	userConfig.SetDefault(configKeyNotifications, true)
	userConfig.SetDefault(configKeyBaudRate, defaultBaudRate)
	userConfig.SetDefault(configKeyAutoReconnect, true)
	userConfig.SetDefault(configKeyNoBoard, false)
	userConfig.SetDefault(configKeyStartInTray, true)
	userConfig.SetDefault(configKeySessionRefresh, 0)
	userConfig.SetDefault(configKeyModeSliderEnds, defaultModeSliderEnds)

	internalConfig := viper.New()
	internalConfig.SetConfigName(internalConfigName)
	internalConfig.SetConfigType(configType)
	internalConfig.AddConfigPath(internalConfigPath)

	cc.userConfig = userConfig
	cc.internalConfig = internalConfig

	logger.Debug("Created config instance")

	return cc, nil
}

// Load reads deej's config files from disk and tries to parse them
func (cc *CanonicalConfig) Load() error {
	cc.loadLock.Lock()
	defer cc.loadLock.Unlock()

	cc.logger.Debugw("Loading config", "path", userConfigFilepath)

	// make sure it exists
	if !util.FileExists(userConfigFilepath) {
		cc.logger.Warnw("Config file not found", "path", userConfigFilepath)
		cc.notifier.Notify("Cannot find the configuration",
			fmt.Sprintf("Put %s in the deej folder, then start deej again.", userConfigFilepath))

		return fmt.Errorf("config file doesn't exist: %s", userConfigFilepath)
	}

	// remember what the file looked like, so a write that changes nothing does not reload
	if raw, err := os.ReadFile(userConfigFilepath); err == nil {
		cc.reloadLock.Lock()
		cc.loadedHash = sha256.Sum256(raw)
		cc.reloadLock.Unlock()
	}

	// load the user config
	if err := cc.userConfig.ReadInConfig(); err != nil {
		cc.logger.Warnw("Viper failed to read user config", "error", err)

		// if the error is yaml-format-related, show a sensible error. otherwise, show 'em to the logs
		if strings.Contains(err.Error(), "yaml:") {
			cc.notifier.Notify("The configuration is not correct",
				fmt.Sprintf("Make sure that %s is in correct YAML format.", userConfigFilepath))
		} else {
			cc.notifier.Notify("Cannot load the configuration", "For more information, look in the deej nuts log file.")
		}

		return fmt.Errorf("read user config: %w", err)
	}

	// load the internal config - this doesn't have to exist, so it can error
	if err := cc.internalConfig.ReadInConfig(); err != nil {
		cc.logger.Debugw("Viper failed to read internal config", "error", err, "reminder", "this is fine")
	}

	// canonize the configuration with viper's helpers
	if err := cc.populateFromVipers(); err != nil {
		cc.logger.Warnw("Failed to populate config fields", "error", err)
		return fmt.Errorf("populate config fields: %w", err)
	}

	cc.logger.Info("Loaded config successfully")
	cc.logger.Infow("Config values",
		"sliderMapping", cc.SliderMapping,
		"connectionInfo", cc.ConnectionInfo,
		"invertSliders", cc.InvertSliders)

	return nil
}

// SubscribeToChanges allows external components to receive updates when the config is reloaded
func (cc *CanonicalConfig) SubscribeToChanges() chan bool {
	c := make(chan bool)
	cc.reloadConsumers = append(cc.reloadConsumers, c)

	return c
}

// ReloadSignal gives a channel that gets one signal after a config reload. a signal that nobody
// has read yet is not repeated. it reads every reload at once, so it never blocks the reload
func (cc *CanonicalConfig) ReloadSignal() <-chan struct{} {
	in := cc.SubscribeToChanges()
	out := make(chan struct{}, 1)
	go func() {
		defer recoverCrash()
		for range in {
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()
	return out
}

// ExpectOwnWrite tells the watcher that the next reload comes from a write deej made itself (the
// settings window or the quick popup): that reload does not show the "loaded again" toast
func (cc *CanonicalConfig) ExpectOwnWrite() {
	cc.reloadLock.Lock()
	cc.ownWriteUntil = time.Now().Add(ownWriteWindow)
	cc.reloadLock.Unlock()
}

const (
	ownWriteWindow = 3 * time.Second
	reloadDebounce = 300 * time.Millisecond
)

// WatchConfigFileChanges starts watching for configuration file changes
// and attempts reloading the config when they happen
func (cc *CanonicalConfig) WatchConfigFileChanges() {
	cc.logger.Debugw("Starting to watch user config file for changes", "path", userConfigFilepath)

	// our own watcher, not viper.WatchConfig: viper's watcher calls ReadInConfig in its own
	// goroutine, at the same time as our Load reads the same viper instance (a data race). now
	// only Load touches viper, one call at a time (loadLock)
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		cc.logger.Warnw("Failed to start config file watcher", "error", err)
		<-cc.stopWatcherChannel
		return
	}
	defer watcher.Close()

	// watch the folder, not the file: editors that save with a rename replace the file, and a
	// watch on the old file would stop
	dir := filepath.Dir(userConfigFilepath)
	if err := watcher.Add(dir); err != nil {
		cc.logger.Warnw("Failed to watch config folder", "error", err, "dir", dir)
		<-cc.stopWatcherChannel
		return
	}
	target := filepath.Clean(userConfigFilepath)

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if filepath.Clean(event.Name) != target || event.Op&(fsnotify.Write|fsnotify.Create) == 0 {
				continue
			}

			// editors and os.WriteFile write a file in several steps (truncate, write, ...): wait
			// until the events stop, then reload once
			cc.reloadLock.Lock()
			if cc.reloadTimer != nil {
				cc.reloadTimer.Stop()
			}
			cc.reloadTimer = time.AfterFunc(reloadDebounce, cc.reloadIfChanged)
			cc.reloadLock.Unlock()

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			cc.logger.Warnw("Config file watcher error", "error", err)

		case <-cc.stopWatcherChannel:
			cc.logger.Debug("Stopping user config file watcher")
			cc.stopReloadTimer()
			return
		}
	}
}

// stopReloadTimer cancels a pending debounced reload
func (cc *CanonicalConfig) stopReloadTimer() {
	cc.reloadLock.Lock()
	if cc.reloadTimer != nil {
		cc.reloadTimer.Stop()
	}
	cc.reloadLock.Unlock()
}

// reloadIfChanged reloads the config file when its content differs from what was loaded last
func (cc *CanonicalConfig) reloadIfChanged() {
	raw, err := os.ReadFile(userConfigFilepath)
	if err != nil {
		cc.logger.Warnw("Failed to read config file for reload", "error", err)
		return
	}

	cc.reloadLock.Lock()
	same := sha256.Sum256(raw) == cc.loadedHash
	cc.reloadLock.Unlock()
	if same {
		cc.logger.Debug("Config file written without changes, not reloading")
		return
	}

	cc.logger.Debug("Config file modified, attempting reload")

	if err := cc.Load(); err != nil {
		cc.logger.Warnw("Failed to reload config file", "error", err)
		return
	}

	cc.logger.Info("Reloaded config successfully")

	cc.reloadLock.Lock()
	own := time.Now().Before(cc.ownWriteUntil)
	cc.ownWriteUntil = time.Time{}
	cc.reloadLock.Unlock()

	// the settings window has its own "Saved" message
	if !own {
		cc.notifier.Notify("Configuration loaded again", "deej nuts uses your changes now.")
	}

	cc.onConfigReloaded()
}

// StopWatchingConfigFile signals our filesystem watcher to stop
func (cc *CanonicalConfig) StopWatchingConfigFile() {
	cc.stopWatcherChannel <- true
}

func (cc *CanonicalConfig) populateFromVipers() error {

	// merge the slider mappings from the user and internal configs
	cc.SliderMapping = sliderMapFromConfigs(
		cc.userConfig.GetStringMapStringSlice(configKeySliderMapping),
		cc.internalConfig.GetStringMapStringSlice(configKeySliderMapping),
	)

	// get the rest of the config fields - viper saves us a lot of effort here
	cc.ConnectionInfo.COMPort = strings.TrimSpace(cc.userConfig.GetString(configKeyCOMPort))
	if cc.ConnectionInfo.COMPort == "" {
		cc.ConnectionInfo.COMPort = autoCOMPort
	}

	cc.ConnectionInfo.BaudRate = cc.userConfig.GetInt(configKeyBaudRate)
	if cc.ConnectionInfo.BaudRate <= 0 {
		cc.logger.Warnw("Invalid baud rate specified, using default value",
			"key", configKeyBaudRate,
			"invalidValue", cc.ConnectionInfo.BaudRate,
			"defaultValue", defaultBaudRate)

		cc.ConnectionInfo.BaudRate = defaultBaudRate
	}

	cc.InvertSliders = cc.userConfig.GetBool(configKeyInvertSliders)
	cc.NoiseReductionLevel = normalizeNoiseReduction(cc.userConfig.GetString(configKeyNoiseReductionLevel))
	cc.AutoReconnect = cc.userConfig.GetBool(configKeyAutoReconnect)
	cc.NoBoard = cc.userConfig.GetBool(configKeyNoBoard)
	cc.StartInTray = cc.userConfig.GetBool(configKeyStartInTray)

	cc.Automations = automationsFromMap(cc.userConfig.GetStringMapString(configKeyAutomations))
	cc.Appearance = appearanceFromMap(cc.userConfig.GetStringMapString(configKeyAppearance))

	cc.SliderCurve = strings.ToLower(cc.userConfig.GetString(configKeySliderCurve))
	if !validCurve(cc.SliderCurve) {
		cc.SliderCurve = curveLinear
	}
	cc.SliderDeadzone = clampInt(cc.userConfig.GetInt(configKeySliderDeadzone), 0, 25)
	cc.ModeSliderEnds = clampInt(cc.userConfig.GetInt(configKeyModeSliderEnds), 0, 35)
	cc.SliderOptions = parseSliderOptions(cc.userConfig.GetStringMap(configKeySliderOptions))
	cc.Hotkeys = hotkeysFromMap(cc.userConfig.GetStringMapString(configKeyHotkeys))
	cc.AudioOutput = AudioOutput{
		Devices:    cleanDeviceNames(cc.userConfig.GetStringSlice(configKeyAudioOutput + ".devices")),
		AppDevices: cleanAppDevices(cc.userConfig.GetStringMapString(configKeyAudioOutput + ".app_devices")),
	}

	cc.Modes = parseModes(cc.userConfig.Get(configKeyModes))

	cc.UpdateCheck = true
	if v, ok := cc.userConfig.GetStringMapString(configKeyUpdates)["check"]; ok {
		cc.UpdateCheck = strings.EqualFold(strings.TrimSpace(v), "true")
	}

	cc.BoardLights = normalizeBoardLights(cc.userConfig.GetString(configKeyBoardLights))
	cc.Outputs = filterOutputsOnLoad(parseOutputs(cc.userConfig.Get(configKeyOutputs)), cc.logger.Warnw)
	cc.OBS = parseOBS(cc.userConfig.Get(configKeyOBS))
	if err := validateOBSConfig(&cc.OBS); err != nil {
		cc.logger.Warnw("Ignoring the OBS settings in config.yaml that are not valid", "reason", err.Error())
		cc.OBS = defaultOBSConfig()
	}

	cc.Notifications = cc.userConfig.GetBool(configKeyNotifications)
	if tn, ok := cc.notifier.(interface{ SetEnabled(bool) }); ok {
		tn.SetEnabled(cc.Notifications)
	}

	cc.SessionRefreshInterval = cc.userConfig.GetInt(configKeySessionRefresh)
	if cc.SessionRefreshInterval < 0 {
		cc.SessionRefreshInterval = 0
	}

	cc.logger.Debug("Populated config fields from vipers")

	return nil
}

func (cc *CanonicalConfig) onConfigReloaded() {
	cc.logger.Debug("Notifying consumers about configuration reload")

	for _, consumer := range cc.reloadConsumers {
		consumer <- true
	}
}

// normalizeNoiseReduction returns low, default or high (anything else, such as "High " or a typo,
// is "default"), so the settings window can always save the value back
func normalizeNoiseReduction(s string) string {
	switch s = strings.ToLower(strings.TrimSpace(s)); s {
	case "low", "default", "high":
		return s
	}
	return "default"
}
