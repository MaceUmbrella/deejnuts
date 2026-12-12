package deej

import (
	"fmt"
	"runtime"
	"time"

	"github.com/getlantern/systray"

	"github.com/omriharel/deej/pkg/deej/icon"
)

func (d *Deej) initializeTray(onDone func()) {
	logger := d.logger.Named("tray")

	onReady := func() {
		logger.Debug("Tray instance ready")

		systray.SetTemplateIcon(icon.DeejLogo, icon.DeejLogo)
		systray.SetTitle("deej nuts")
		systray.SetTooltip(trayTooltipOn)
		d.watchTrayIcon()

		// left-clicking the tray icon opens quick settings, like a VPN app's mini panel
		systray.SetOnLeftClick(d.ToggleQuickSettings)

		// windows: right-click opens deej's own menu (menu.html), drawn in the app's theme, with
		// the volume control switch. no native items, so windows shows no plain menu as well
		if runtime.GOOS == "windows" {
			systray.SetOnRightClick(d.ShowTrayMenu)
			onDone()
			return
		}

		quickSettings := systray.AddMenuItem("Quick settings", "Turn volume control on and off, and change common settings")

		pause := systray.AddMenuItem("Pause volume control", "The sliders do not change the volume until you turn this off")
		d.onPauseChanged = func(paused bool) {
			if paused {
				pause.Check()
			} else {
				pause.Uncheck()
			}
		}

		openSettings := systray.AddMenuItem("Settings", "Select the apps for each slider, the COM port and the startup options")
		openSettings.SetIcon(icon.EditConfig)

		// shown while apps are waiting for a yes (automation mode "ask")
		reviewApps := systray.AddMenuItem("Review new apps", "Select if new apps join their slider")
		reviewApps.Hide()
		go d.updateReviewMenuItem(reviewApps)

		editConfig := systray.AddMenuItem("Edit config file", "Open the configuration file in Notepad")
		editConfig.SetIcon(icon.EditConfig)

		refreshSessions := systray.AddMenuItem("Scan audio again", "Do this if an app does not respond to its slider")
		refreshSessions.SetIcon(icon.RefreshSessions)

		if d.version != "" {
			systray.AddSeparator()
			versionInfo := systray.AddMenuItem(d.version, "")
			versionInfo.Disable()
		}

		systray.AddSeparator()
		quit := systray.AddMenuItem("Quit", "Stop deej and quit")

		// wait on things to happen
		go func() {
			defer d.recoverFromPanic()
			for {
				select {

				// quit
				case <-quit.ClickedCh:
					logger.Info("Quit menu item clicked, stopping")

					d.signalStop()

				case <-quickSettings.ClickedCh:
					d.ToggleQuickSettings()

				case <-pause.ClickedCh:
					d.SetPaused(!d.Paused())

				// review apps waiting for the user's ok
				case <-reviewApps.ClickedCh:
					logger.Info("Review new apps menu item clicked")
					d.OpenSettings()

				// settings window
				case <-openSettings.ClickedCh:
					logger.Info("Settings menu item clicked")
					d.OpenSettings()

				// edit config
				case <-editConfig.ClickedCh:
					logger.Info("Edit config menu item clicked, opening config for editing")
					d.editConfigFile()

				// refresh sessions
				case <-refreshSessions.ClickedCh:
					logger.Info("Refresh sessions menu item clicked, triggering session map refresh")

					// performance: the reason that forcing a refresh here is okay is that users can't spam the
					// right-click -> select-this-option sequence at a rate that's meaningful to performance
					d.sessions.refreshSessions(true)
				}
			}
		}()

		// actually start the main runtime
		onDone()
	}

	onExit := func() {
		logger.Debug("Tray exited")
	}

	// start the tray icon
	logger.Debug("Running in tray")
	systray.Run(onReady, onExit)
}

func (d *Deej) stopTray() {
	d.logger.Debug("Quitting tray")
	systray.Quit()
}

// updateReviewMenuItem keeps the "Review new apps" tray item in step with apps waiting for the user
func (d *Deej) updateReviewMenuItem(item *systray.MenuItem) {
	shown := -1

	for {
		count := len(d.sessions.PendingApps())

		if count != shown {
			if count == 0 {
				item.Hide()
			} else {
				if count == 1 {
					item.SetTitle("Review 1 new app")
				} else {
					item.SetTitle(fmt.Sprintf("Review %d new apps", count))
				}
				item.Show()
			}
			shown = count
		}

		time.Sleep(5 * time.Second)
	}
}
