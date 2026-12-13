This is getlantern/systray at d3ab4fd25d99 (Apache 2.0, see LICENSE) with one addition for deej:
`SetOnLeftClick`, so a left click on the tray icon can open deej's quick settings popup.

## Build changes (deej 1.3)

- Removed the optional "app window" (ShowAppWindow) on Linux and macOS. deej has its own settings
  window, and dropping it removes the WebKitGTK / WebKit build dependency.
- Linux builds use Ayatana AppIndicator (`libayatana-appindicator3-dev`), which current distros ship.
  Build with `-tags legacy_appindicator` to use the older `libappindicator3-dev`.
- SetOnRightClick (Windows): runs a callback on right-click; deej then adds no menu items and draws a themed menu itself.

## Windows robustness (deej nuts)

- Explorer restart: the hidden main window is subclassed (`wndProc`). On the "TaskbarCreated" message
  the notify icon is added again (NIM_ADD, then NIM_SETVERSION) with the last icon and tooltip. The
  last icon handle comes from our own `LoadImage` of each icon, and `SetTooltip` keeps the last tooltip.
- Sleep/wake: the same `wndProc` handles WM_POWERBROADCAST (PBT_APMRESUMEAUTOMATIC and
  PBT_APMRESUMESUSPEND) and calls the function from `SetOnResume`. Both messages can arrive for one
  wake-up, so the caller must debounce. `SetOnResume` is a no-op outside Windows.
- Device changes: `wndProc` also handles WM_DEVICECHANGE with DBT_DEVNODESCHANGED and calls the function from
  `SetOnDeviceChange` (a no-op outside Windows). deej uses it to reconnect the board without polling.
- Failed tray updates (2.0): `SetIcon` and `SetTooltip` no longer panic when Shell_NotifyIcon fails.
  They send the last icon and tooltip again after 2 s (NIM_MODIFY, else NIM_ADD). The panic stopped
  deej once while explorer was busy.
