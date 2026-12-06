# How deej works

This is a tour of the desktop client, for anyone who wants to change it. The Arduino side is
unchanged from upstream deej: the board prints every slider's value (0 to 1023) on one line,
separated by `|`, many times a second.

```
board ──serial──▶ SerialIO ──slider events──▶ sessionMap ──▶ audio sessions (per app, master, mic…)
                     │                             ▲
                     └──▶ volume popup             │ config.yaml (watched, reloaded on change)
settings window / quick popup ──HTTP (localhost)───┘
```

All the Go code lives in `pkg/deej`. `cmd/main.go` is the entry point.

## Startup

1. `paths.go` picks the working folder. An installed deej (one with the installer's `deej-installed`
   marker next to the exe) keeps its files in `%APPDATA%\deej`; a portable copy uses its own folder.
2. If deej is already running, `SignalRunningInstance` asks it to open its settings window and exits,
   so there's only ever one copy.
3. `deej.go` loads the config, starts the tray icon, the serial reader, the session map, the
   settings server, the volume popup, the hotkeys and the daily update check.

## Reading the board (`serial.go`, `ports.go`, `health.go`)

- `com_port: auto` runs `DetectDeejPorts`, which opens every serial port, listens for a moment, and
  keeps the one sending lines that look like `512|1023|0`. USB IDs of common Arduino boards are tried first.
- Each good line is parsed, run through noise reduction, and turned into slider move events.
  `sliderVolume` in `slider_options.go` applies the dead zone, invert and curve. They are the same for all sliders.
- When the board goes quiet or is unplugged, `scheduleReconnect` keeps retrying. For a few seconds
  after it reconnects, volumes ramp up gently instead of jumping (`setVolume` in `session_map.go`).
- `boardHealth` counts good and garbled lines, updates per second, disconnects and per-slider jitter,
  and turns them into the warnings on the Board page.
- Keyboard sliders and the on-screen test sliders call `InjectValue`, which sends the same events a
  real board would.

## Applying volume (`session_map.go`, `session_finder_*.go`, `categories.go`)

- A *session finder* lists the audio sessions on the system. Windows uses WASAPI
  (`session_finder_windows.go`), Linux uses PulseAudio (`session_finder_linux.go`), and macOS uses
  AppleScript for master and mic only (`session_finder_darwin.go`).
- `sessionMap` keeps those sessions keyed by process name and maps each slider to its targets:
  app names, `master`, `mic`, `system`, device names, `deej.current`, `deej.unmapped`, and the
  categories `deej.games`, `deej.music`, `deej.voice` and `deej.browsers`.
- `categories.go` decides what kind of app something is: from a list of known apps, Unreal's
  `-Win64-Shipping.exe` naming, and game library folders (Steam, Epic, GOG, Xbox and more).
- `automations.go` holds the per-category choice (auto, ask, off) and the user's remembered answers
  in `logs/app_choices.json`.
- When testing mode or pause is on (`pause.go`), slider events are read but never applied.

## Settings (`settings_server.go`, `settings/`)

- The settings UI is plain HTML, CSS and JavaScript in `pkg/deej/settings`, embedded with `go:embed`.
  `common.js` holds shared helpers, the icon set and the dropdown control. `app.js` is the main
  window, `quick.js` the tray popup.
- `settings_server.go` serves it on `127.0.0.1` at a random port, with a random token every request
  must carry, so other programs and web pages can't change your settings.
- On Windows the pages open in a WebView2 window (`settings_window_windows.go`). Elsewhere they open
  in the browser.
- Saving goes through `config_writer.go`, which edits `config.yaml` as a YAML tree so your comments
  and layout survive. deej already watches that file, so a save applies right away.

## Everything else

| File | What it does |
| --- | --- |
| `overlay*.go` | The on-screen volume popup (Windows, drawn with GDI in a layered window). |
| `hotkeys*.go` | Global hotkeys with `RegisterHotKey` (Windows). |
| `backup.go` | Zips `config.yaml` and `app_choices.json` to Downloads, and restores them. |
| `updates.go` | Reads the latest GitHub release, downloads the installer, checks it against `checksums.txt`, and runs it silently. |
| `device_change.go` | Re-applies slider levels when Windows switches the default audio device (optional). |
| `autostart_*.go` | Start at login: the registry Run key, an XDG autostart file, or a LaunchAgent. |
| `installer/deej.nsi` | The NSIS installer and uninstaller. |
| `third_party/systray` | A copy of getlantern/systray with left-click support and no WebKit dependency (see `DEEJ_CHANGES.md`). |

## Adding a platform feature

Platform code is split by file name (`_windows.go`, `_linux.go`, `_darwin.go`) or by a
`//go:build !windows` line for code shared by Linux and macOS. Add the Windows version and a no-op
or simple fallback for the others, so every platform keeps building.
