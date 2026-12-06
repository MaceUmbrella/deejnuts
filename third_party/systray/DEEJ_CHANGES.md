This is getlantern/systray at d3ab4fd25d99 (Apache 2.0, see LICENSE) with one addition for deej:
`SetOnLeftClick`, so a left click on the tray icon can open deej's quick settings popup.

## Build changes (deej 1.3)

- Removed the optional "app window" (ShowAppWindow) on Linux and macOS. deej has its own settings
  window, and dropping it removes the WebKitGTK / WebKit build dependency.
- Linux builds use Ayatana AppIndicator (`libayatana-appindicator3-dev`), which current distros ship.
  Build with `-tags legacy_appindicator` to use the older `libappindicator3-dev`.
- SetOnRightClick (Windows): runs a callback on right-click; deej then adds no menu items and draws a themed menu itself.
