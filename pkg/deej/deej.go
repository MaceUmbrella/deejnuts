// Package deej provides a machine-side client that pairs with an Arduino
// chip to form a tactile, physical volume control system/
package deej

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/omriharel/deej/pkg/deej/util"
)

const (

	// when this is set to anything, deej won't use a tray icon
	envNoTray = "DEEJ_NO_TRAY_ICON"
)

// Deej is the main entity managing access to all sub-components
type Deej struct {
	logger   *zap.SugaredLogger
	notifier Notifier
	config   *CanonicalConfig
	serial   *SerialIO
	sessions *sessionMap
	settings *settingsServer
	modes    *modeManager
	integ    *integrations

	stopChannel chan bool
	version     string
	verbose     bool

	openSettingsOnStart bool
	autostarted         bool // started by Windows with --autostart
	firstRun            bool
	splash              *splashScreen // start screen for a slow start, closed when deej is ready

	// while paused, slider moves don't change any volume (quick settings on/off switch)
	paused         atomic.Bool
	keyboardPos    *keyboardSaver
	testing        atomic.Bool
	onPauseChanged func(paused bool)

	// hotkey thread (windows) and the last known "board connected" state
	hotkeyThreadID    atomic.Uint32
	micPush           micPushState
	boardWasConnected atomic.Bool

	overlay *volumeOverlay

	versionTag string // e.g. v1.3.0, empty for development builds
	updates    updateChecker
}

// NewDeej creates a Deej instance
func NewDeej(logger *zap.SugaredLogger, verbose bool) (*Deej, error) {
	logger = logger.Named("deej")

	notifier, err := NewToastNotifier(logger)
	if err != nil {
		logger.Errorw("Failed to create ToastNotifier", "error", err)
		return nil, fmt.Errorf("create new ToastNotifier: %w", err)
	}

	config, err := NewConfig(logger, notifier)
	if err != nil {
		logger.Errorw("Failed to create Config", "error", err)
		return nil, fmt.Errorf("create new Config: %w", err)
	}

	d := &Deej{
		logger:      logger,
		notifier:    notifier,
		config:      config,
		stopChannel: make(chan bool),
		verbose:     verbose,
	}
	crashDeej = d
	setupFatalCrashLog(logger)
	d.modes = newModeManager(d)
	d.integ = newIntegrations(logger)

	serial, err := NewSerialIO(d, logger)
	if err != nil {
		logger.Errorw("Failed to create SerialIO", "error", err)
		return nil, fmt.Errorf("create new SerialIO: %w", err)
	}

	d.serial = serial

	sessionFinder, err := newSessionFinder(logger)
	if err != nil {
		logger.Errorw("Failed to create SessionFinder", "error", err)
		return nil, fmt.Errorf("create new SessionFinder: %w", err)
	}

	sessions, err := newSessionMap(d, logger, sessionFinder)
	if err != nil {
		logger.Errorw("Failed to create sessionMap", "error", err)
		return nil, fmt.Errorf("create new sessionMap: %w", err)
	}

	d.sessions = sessions

	logger.Debug("Created deej instance")

	return d, nil
}

// Initialize sets up components and starts to run in the background
func (d *Deej) Initialize() error {
	defer d.recoverFromPanic()

	d.logger.Debug("Initializing")

	// first run without a config file: write a starter one and open the settings window once we're up
	firstRun := false
	configExisted := util.FileExists(userConfigFilepath)
	applySetupMarkerAtStart(configExisted && !legacyMigratedFresh)
	if !configExisted {
		d.logger.Info("No config file found, creating a default one")
		if err := d.config.Save(defaultEditableConfig()); err != nil {
			d.logger.Warnw("Failed to create default config", "error", err)
		} else {
			firstRun = true
		}
	}
	d.firstRun = firstRun

	// load the config for the first time
	if err := d.config.Load(); err != nil {
		d.logger.Errorw("Failed to load config during initialization", "error", err)
		return fmt.Errorf("load config during init: %w", err)
	}

	// d.openSettingsOnStart is set from the command line. a first run opens the window too,
	// except when Windows starts deej and the user wants the tray only
	fromFlag := d.openSettingsOnStart
	d.openSettingsOnStart = fromFlag || firstRun
	if d.autostarted && !fromFlag {
		d.openSettingsOnStart = !d.config.StartInTray
	}

	// a slow start (longer than the chosen delay until the tray is ready) shows a small start screen
	if d.config.Appearance.Splash {
		delay := time.Duration(clampInt(d.config.Appearance.SplashDelay, 0, 10)) * time.Second
		d.splash = newSplash(delay-time.Since(processStart), d.config.Appearance.Theme)
	}

	// initialize the session map
	if err := d.sessions.initialize(); err != nil {
		d.splash.Close()
		d.logger.Errorw("Failed to initialize session map", "error", err)
		return fmt.Errorf("init session map: %w", err)
	}

	// decide whether to run with/without tray
	if _, noTraySet := os.LookupEnv(envNoTray); noTraySet {

		d.logger.Debugw("Running without tray icon", "reason", "envvar set")

		// run in main thread while waiting on ctrl+C
		d.setupInterruptHandler()
		d.run()

	} else {
		d.setupInterruptHandler()
		d.initializeTray(d.run)
	}

	return nil
}

// SetVersionTag records the release version (e.g. v1.3.0), used for update checks
func (d *Deej) SetVersionTag(tag string) {
	d.versionTag = tag
}

// SetVersion causes deej to add a version string to its tray menu if called before Initialize
func (d *Deej) SetVersion(version string) {
	d.version = version
}

// Verbose returns a boolean indicating whether deej is running in verbose mode
func (d *Deej) Verbose() bool {
	return d.verbose
}

func (d *Deej) setupInterruptHandler() {
	interruptChannel := util.SetupCloseHandler()

	go func() {
		defer d.recoverFromPanic()
		signal := <-interruptChannel
		d.logger.Debugw("Interrupted", "signal", signal)
		d.signalStop()
	}()
}

func (d *Deej) run() {
	defer d.recoverFromPanic()

	d.logger.Info("Run loop starting")
	d.splash.Close()

	// watch the config file for changes
	go func() {
		defer d.recoverFromPanic()
		d.config.WatchConfigFileChanges()
	}()

	// re-scan audio sessions periodically if the user turned that on
	d.sessions.startAutoRefresh()

	d.startSettingsServer()
	d.applyInstallerAutostart()
	d.startVolumeOverlay()
	d.startHotkeys()
	d.startModes()
	d.startIntegrations()
	d.startUpdateChecks()
	d.watchDefaultDevice()
	d.watchPowerResume()
	d.watchDeviceChange()
	d.watchForBoard()
	d.startKeyboardPositions()

	if d.firstRun {
		d.notifier.Notify("Welcome to deej nuts", "Follow the steps in the settings window to set up deej.")
	}
	if d.openSettingsOnStart {
		go d.OpenSettings()
	}

	// connect to the arduino for the first time
	go func() {
		defer d.recoverFromPanic()
		if err := d.serial.Start(); errors.Is(err, errNoBoard) {
			d.logger.Info("No board mode: not looking for a board")
		} else if err != nil {
			d.logger.Warnw("Failed to start first-time serial connection", "error", err)

			// with auto reconnect on, stay running and keep trying. the settings window can fix the port
			if d.config.AutoReconnect {
				d.logger.Infow("Will keep trying to connect in the background", "comPort", d.config.ConnectionInfo.COMPort)

				// the welcome toast already covers a first run
				if errors.Is(err, os.ErrPermission) {
					port := d.config.ConnectionInfo.COMPort
					if strings.EqualFold(port, autoCOMPort) {
						port = "your board"
					}
					d.notifier.Notify(fmt.Sprintf("Cannot connect to %s", port),
						"Another program uses this port, for example a second deej or a serial monitor. deej tries again.")
				} else if !d.firstRun {
					where := ""
					if !strings.EqualFold(d.config.ConnectionInfo.COMPort, autoCOMPort) {
						where = " on " + d.config.ConnectionInfo.COMPort
					}

					d.notifier.Notify("deej nuts is looking for your board"+where,
						"deej connects when you connect the board. To change the port, right-click the tray icon and open Settings.")
				}

				d.serial.scheduleReconnect()

				// If the port is busy, that's because something else is connected - notify and quit
			} else if errors.Is(err, os.ErrPermission) {
				d.logger.Warnw("Serial port seems busy, notifying user and closing",
					"comPort", d.config.ConnectionInfo.COMPort)

				d.notifier.Notify(fmt.Sprintf("Cannot connect to %s", d.config.ConnectionInfo.COMPort),
					"Another program uses this port. Close all serial monitors and other copies of deej.")

				d.signalStop()

				// also notify if the COM port they gave isn't found, maybe their config is wrong
			} else if errors.Is(err, os.ErrNotExist) {
				d.logger.Warnw("Provided COM port seems wrong, notifying user and closing",
					"comPort", d.config.ConnectionInfo.COMPort)

				d.notifier.Notify(fmt.Sprintf("Cannot connect to %s", d.config.ConnectionInfo.COMPort),
					"This serial port does not exist. Make sure that the port in your settings is correct.")

				d.signalStop()
			}
		}
	}()

	// wait until stopped (gracefully)
	<-d.stopChannel
	d.logger.Debug("Stop channel signaled, terminating")

	if err := d.stop(); err != nil {
		d.logger.Warnw("Failed to stop deej", "error", err)
		os.Exit(1)
	} else {
		// exit with 0
		os.Exit(0)
	}
}

func (d *Deej) signalStop() {
	d.logger.Debug("Signalling stop channel")
	d.stopChannel <- true
}

func (d *Deej) stop() error {
	d.logger.Info("Stopping")

	removeInstanceFile()

	d.config.StopWatchingConfigFile()
	if err := d.micPush.Shutdown(); err != nil {
		d.logger.Warnw("Could not put back the microphone mute state", "error", err)
	}
	d.serial.Stop()
	d.integ.stop()

	// release the session map
	if err := d.sessions.release(); err != nil {
		d.logger.Errorw("Failed to release session map", "error", err)
		return fmt.Errorf("release session map: %w", err)
	}

	d.stopTray()

	// attempt to sync on exit - this won't necessarily work but can't harm
	d.logger.Sync()

	return nil
}

// the start screen shows only if deej is not ready this long after the process started

var processStart = time.Now()
