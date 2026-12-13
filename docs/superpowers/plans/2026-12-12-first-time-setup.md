# First-time Setup and No-board Use Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A step-by-step setup guide on first start (three paths: new to deej, new to deej nuts, no board), a
"Run setup again" option, and polish for long-term board-less use.

**Architecture:** Go side adds two config keys (`no_board`, `hotkeys.slider_start`), a serial gate for no-board,
a board-appears watcher, keyboard-slider start positions, and setup endpoints. UI side adds `settings/setup.js`,
a full-window layer inside the settings window that edits a draft `EditableConfig` and saves once at Finish.

**Tech Stack:** Go 1.22 (module `github.com/omriharel/deej`), plain HTML/CSS/JS in `pkg/deej/settings/` (go:embed).

**Spec:** `docs/superpowers/specs/2026-12-12-first-time-setup-design.md` (read it; this plan does not repeat it).

## Global Constraints

- All user-facing text: ASD-STE100 Simplified Technical English (~80%), sentence case, no jargon.
- Max one vertical scroll bar (the window), avoid horizontal ones (wrap); no "…" on important text.
- Source files use CRLF. Check gofmt with `tr -d '\r' < file | gofmt -l`. Keep CRLF in edited files.
- Untagged `_test.go` files run on Linux/macOS CI: no Windows-only expectations there. Shared (untagged) files
  never call functions that exist only in `_windows.go`; add a `//go:build !windows` stub instead.
- New `/api/*` paths go in `apiMethods` (`settings_server.go:143`) and get a `mux.HandleFunc` (`:88-123`).
- New settings rows get synonyms in `KEYWORDS` in `settings/search.js`; `node scripts/test-search.mjs` passes.
- Reuse UI components from `common.js`: `fader()`, `draggableFader()`, `dropdown()`, `appTile()`, `ICONS`,
  `openPickerFor(ctx)` (app.js), and `motion()`. No new frameworks.
- Version 2.0.0 (passed at build time with `-X main.versionTag=v2.0.0`; `installer/build-installer.sh`).
- Do not push or tag. Commit with author `Claude <noreply@anthropic.com>`
  (`git -c user.name=Claude -c user.email=noreply@anthropic.com commit ...`), message ending with
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Downgrade safety: a 2.0 config must load in 1.9.x (keep writing `slider_keys: steps`).

## Review Focus

1. **Guide closed halfway** (window X, Esc, app quit): config.yaml unchanged, no backup zip, no marker; the
   guide opens again on the next manual Settings open. → test in Task 7 (`TestSetupSkipVsCloseLeavesConfig`).
2. **`no_board` toggled while running** (Board page switch, or guide finish): serial stops with no reconnect
   loop and no "board not found" log lines; turning it off reconnects as before. → Task 2
   (`TestNoBoardStartRefuses`, `TestNoBoardReloadStopsAndStarts`).
3. **Start option with a master slider** (`full` and `remember`), including a slider with a list of targets
   where one is `master`: never set. → Task 4 (`TestStartPositionsSkipMaster`).
4. **Old config with `slider_keys: levels`**: loads as steps, keys move in steps, file still loads in 1.9.x.
   → Task 1 (`TestSliderKeysLevelsReadAsSteps`).
5. **Path 2 import of a bad file** (no `slider_mapping`, not YAML, unknown targets): error shown, step stays;
   unknown targets kept as typed. → Task 7 (`TestReadUpstreamConfig`).

---

### Task 1: Config keys `no_board` and `hotkeys.slider_start`; steps only

**Files:**
- Modify: `pkg/deej/config.go` (key const, default, read into `CanonicalConfig`), `pkg/deej/config_writer.go`
  (`EditableConfig`, writer, `newKeyComments`, `defaultEditableConfig`), `pkg/deej/hotkeys.go`,
  `pkg/deej/default_config.yaml` (comment lines for the new keys), validation in `validateEditableConfig`.
- Test: `pkg/deej/config_writer_test.go`, `pkg/deej/hotkeys_test.go`

**Interfaces:**
- Produces: `const configKeyNoBoard = "no_board"`; `CanonicalConfig.NoBoard bool`; `EditableConfig.NoBoard bool`
  (`json:"noBoard"`); `Hotkeys.SliderStart string` (`json:"sliderStart"`, yaml key `slider_start`);
  consts `sliderStartCurrent = "current"`, `sliderStartRemember = "remember"`, `sliderStartFull = "full"`;
  default `current`. `sliderKeysLevels` const removed; `Hotkeys.SliderKeys` always `"steps"` after
  `normalized()`.

- [ ] **Step 1: Write failing tests**
  - `TestNoBoardRoundTrip`: save `EditableConfig{NoBoard: true, ...defaults}`, load → `NoBoard == true`;
    the written YAML contains `no_board: true`; default config → `NoBoard == false`.
  - `TestSliderStartParse`: `hotkeysFromMap` with `slider_start` = `"remember"` → `"remember"`, `"FULL"` →
    `"full"`, `""` / `"junk"` → `"current"`; `normalized()` keeps valid values.
  - `TestSliderKeysLevelsReadAsSteps`: `hotkeysFromMap({"slider_keys":"levels"}).normalized().SliderKeys ==
    "steps"`; the writer writes `slider_keys: steps`.
- [ ] **Step 2: Run** `go test ./pkg/deej -run "TestNoBoardRoundTrip|TestSliderStartParse|TestSliderKeysLevels"` → FAIL.
- [ ] **Step 3: Implement.** Comment for `no_board` in `newKeyComments`: "no board: deej does not look for a
  board. use the keyboard sliders and the faders in the tray popup". Replace the `configKeyHotkeys` comment's
  "slider_keys: levels ..." sentence with "slider_start: current (start from the app volume), remember (last
  positions) or full (apps at 100%, master is not changed)". `validateEditableConfig` rejects an unknown
  `SliderStart` with "When deej starts: choose current, remember or full."
- [ ] **Step 4: Run** `go test ./pkg/deej` → PASS (all, incl. `TestFirstRunConfigIsMasterOnlyAndAuto`).
- [ ] **Step 5: Commit** "Config: no_board, slider_start, keyboard steps only".

### Task 2: No-board serial gate, tray icon, keyboard sliders

**Files:**
- Modify: `pkg/deej/serial.go` (`Start`, `scheduleReconnect`, `setupOnConfigReload`, `Status`),
  `pkg/deej/hotkeys.go` (`keyboardSlidersOn`), `pkg/deej/tray_icon.go` (`watchTrayIcon`),
  `pkg/deej/deej.go` (first `serial.Start` goroutine ~line 232), `pkg/deej/settings_server.go` (`/api/live`
  and `/api/state` JSON), `pkg/deej/diagnostics.go` (one line "No board: yes/no").
- Test: `pkg/deej/serial_noboard_test.go` (new, untagged)

**Interfaces:**
- Consumes: `CanonicalConfig.NoBoard` (Task 1).
- Produces: `var errNoBoard = errors.New("serial: no board mode")`; `SerialStatus.NoBoard bool`
  (`json:"noBoard"`); `/api/live` and `/api/state` carry `noBoard`. `keyboardSlidersOn()` = setting &&
  (`NoBoard` || !`boardConnected()`).

- [ ] **Step 1: Write failing tests** (use the existing test helpers that build a `SerialIO` with a config;
  see `serial_test.go` / `default_port_test.go` for the pattern):
  - `TestNoBoardStartRefuses`: config `NoBoard=true` → `Start()` returns `errNoBoard`, no port is opened
    (the fake/port-open hook is never called), `scheduleReconnect()` does not schedule.
  - `TestNoBoardReloadStopsAndStarts`: running with a fake connection, reload with `NoBoard=true` → `Stop`
    called and `Status().NoBoard == true`; reload back to false → `Start` attempted once.
  - `TestKeyboardSlidersOnNoBoard`: setting on + NoBoard → true even if `boardConnected()` would be true.
- [ ] **Step 2: Run** `go test ./pkg/deej -run "TestNoBoard|TestKeyboardSlidersOnNoBoard"` → FAIL.
- [ ] **Step 3: Implement.** In `deej.go`, when `Start` returns `errNoBoard`, log one info line "No board mode:
  not looking for a board" and do not enter the retry path. In `watchTrayIcon` use the normal icon when
  `NoBoard`. UI side of this task: in `app.js`/`quick.js`/`menu.js` wherever the status text says the board is
  missing, show nothing (quick popup pill: "Keyboard sliders" when on, else no pill) when `live.noBoard`.
  Tray tooltip: "deej nuts (no board)".
- [ ] **Step 4: Run** `go test ./pkg/deej` → PASS.
- [ ] **Step 5: Commit** "No board mode: no port search, normal tray icon".

### Task 3: Board-appears toast while `no_board` is on

**Files:**
- Create: `pkg/deej/board_watch.go` (shared logic), `pkg/deej/board_watch_windows.go` (subscribe to device
  change), `pkg/deej/board_watch_other.go` (`//go:build !windows`, 5 s ticker)
- Modify: `pkg/deej/ports.go` (let more than one listener receive device-change signals: add
  `subscribeDeviceChange() <-chan struct{}` that fans out from `notifyDeviceChange`; the reconnect loop keeps
  its signal), `pkg/deej/deej.go` (start the watcher in `run()` after the tray).
- Test: `pkg/deej/board_watch_test.go`

**Interfaces:**
- Consumes: `ListSerialPorts() ([]PortInfo, error)`, `PortInfo.Name`, `PortInfo.Likely` (`ports.go`).
- Produces: `func newBoardPorts(seen map[string]bool, ports []PortInfo) []string` (pure: returns names of
  `Likely` ports not in `seen`, adds them to `seen`); `func (d *Deej) watchForBoard()`.

- [ ] **Step 1: Write failing test** `TestNewBoardPorts`: seen empty, ports [COM3 likely, COM1 not likely] →
  ["COM3"]; same call again → []; add COM5 likely → ["COM5"].
- [ ] **Step 2: Run** `go test ./pkg/deej -run TestNewBoardPorts` → FAIL.
- [ ] **Step 3: Implement.** The watcher does nothing unless `NoBoard`. The `seen` set is filled with the
  current ports when `NoBoard` turns on (so already-plugged ports do not toast) and lives for the run.
  Never opens a port. Toast (via `d.notifier.Notify`): title "A board is connected", text "To use it, open
  Settings > Board and select Use my board." One toast per port per run.
- [ ] **Step 4: Run** `go test ./pkg/deej` → PASS.
- [ ] **Step 5: Commit** "No board mode: tell the user when a board is plugged in".

### Task 4: Keyboard slider start positions

**Files:**
- Create: `pkg/deej/keyboard_start.go`
- Modify: `pkg/deej/serial.go` (`injectPosition` / `StepVolume` call a save hook), `pkg/deej/deej.go` (apply
  at start, ~2 s after start like `startModes`).
- Test: `pkg/deej/keyboard_start_test.go`

**Interfaces:**
- Consumes: `Hotkeys.SliderStart` (Task 1), `keyboardSlidersOn()` (Task 2), `SerialIO.InjectValue`.
- Produces:
  - `func startPositions(mode string, mapping map[int][]string, saved map[int]float32, count int) map[int]float32`
    (pure). `current` → empty map. `full` → 1.0 for every index < count whose targets do not contain
    `master` (case-insensitive). `remember` → `saved[i]` for i < count and not master. Index without a
    mapping entry still gets a value (it may be mapped later).
  - `logs/keyboard_sliders.json` = `{"0":0.5,"2":1}`; `func loadKeyboardPositions(path string) map[int]float32`
    (missing/bad file → empty map), `func saveKeyboardPositions(path string, pos map[int]float32) error`.
  - `func (d *Deej) applyKeyboardStart()`; a debounced saver (2 s after the last change) on virtual moves.

- [ ] **Step 1: Write failing tests**
  - `TestStartPositionsSkipMaster`: mapping {0:[master],1:[chrome.exe],2:[master,spotify.exe]}, count 3:
    `full` → {1:1.0}; `remember` with saved {0:0.2,1:0.4,2:0.6} → {1:0.4}; `current` → {}.
  - `TestStartPositionsCount`: `remember`, saved {5:0.3}, count 3 → {}.
  - `TestKeyboardPositionsFile`: save {0:0.5,2:1} to temp dir, load → same; load of a missing file → {};
    load of `not json` → {}.
- [ ] **Step 2: Run** `go test ./pkg/deej -run "TestStartPositions|TestKeyboardPositionsFile"` → FAIL.
- [ ] **Step 3: Implement.** `applyKeyboardStart` runs only when `keyboardSlidersOn()`; it sets positions with
  the normal smooth ramp (same path a reconnect uses: `setVolume(smooth=true)` semantics) and skips while
  paused. The saver only records positions from keyboard steps and popup drags (virtual values), never from a
  board.
- [ ] **Step 4: Run** `go test ./pkg/deej` → PASS.
- [ ] **Step 5: Commit** "Keyboard sliders: choose what happens when deej starts".

### Task 5: Settings pages: steps only, start option, no-board switch, add/remove slider

**Files:**
- Modify: `pkg/deej/hotkeys_windows.go` (remove the levels branch at ~188 and ~252 and
  `keyboardSliderLevels` in `hotkeys.go`), `pkg/deej/settings/index.html`, `pkg/deej/settings/app.js`,
  `pkg/deej/settings/search.js`, `pkg/deej/settings/style.css`.
- Test: `node scripts/test-search.mjs`; `go test ./pkg/deej`; headless Edge screenshot.

**Interfaces:**
- Consumes: `noBoard`, `hotkeys.sliderStart` in the draft config (Task 1), `live.noBoard` (Task 2).

- [ ] **Step 1: Keyboard page.** Remove the steps/levels choice. Add row "When deej starts" with a
  `dropdown()`: "Use the current volume" (`current`), "Use the last positions" (`remember`), "Set apps to
  100%" (`full`); description "Master is not changed." Add `KEYWORDS` (`start`, `remember`, `startup volume`).
- [ ] **Step 2: Board page.** Switch "I have no board" (`noBoard`), description "Use the keyboard sliders and the
  faders in the tray popup. deej does not look for a board." While on: hide the port, find-my-board, health
  and flashing sections and show a card "A board is connected?" with button "Use my board" (sets `noBoard`
  false and saves). KEYWORDS: `laptop`, `no board`, `without board`, `keyboard only`.
- [ ] **Step 3: Sliders page.** When no board is connected or `noBoard`: buttons "Add slider" / "Remove slider"
  below the cards. Add appends an empty slider (`draft.config.sliders.push([])`), max 10; Remove drops the last
  slider and its `sliderOptions` entry, min 1, disabled at the limits.
- [ ] **Step 4: Verify.** `go test ./pkg/deej` → PASS; `node scripts/test-search.mjs` → PASS; build and screenshot
  Keyboard, Board (noBoard on) and Sliders pages with headless Edge (see knowledge.md §12): no inner scroll bar,
  no horizontal scroll.
- [ ] **Step 5: Commit** "Settings: no-board switch, start option, add and remove sliders".

### Task 6: Draggable faders in the quick popup

**Files:**
- Modify: `pkg/deej/settings/quick.js`, `pkg/deej/settings/style.css` if needed.

**Interfaces:**
- Consumes: `POST /api/virtual {slider, value}` (exists, `settings_tools.go:25`), `draggableFader(node, label,
  value, onchange)` (`common.js:197`), `live.noBoard`, `live.connected` / keyboard sliders state.

- [ ] **Step 1: Implement.** When `live.noBoard`, or keyboard sliders are on and no board is connected, the
  slider rows use `draggableFader`; `onchange` posts `/api/virtual` (throttle to one request per 50 ms, last
  value always sent). Otherwise the rows stay read-only as now. The row rebuild-by-signature rule stays (include
  the draggable state in the signature). The popup must never scroll.
- [ ] **Step 2: Verify** with the built app in no-board mode: drag a fader → app volume changes; the remember file
  (Task 4) updates 2 s later. Screenshot the popup in a 360 px iframe (knowledge.md §12).
- [ ] **Step 3: Commit** "Quick popup: drag the faders without a board".

### Task 7: Setup backend (marker, endpoints, upstream config finder, welcome)

**Files:**
- Create: `pkg/deej/setup.go`, `pkg/deej/setup_test.go`
- Modify: `pkg/deej/deej.go` (marker at start; welcome toast text ~line 226), `pkg/deej/settings_server.go`
  (routes + `apiMethods`), `pkg/deej/settings_tools.go` (reuse the backup step of `handleReset`),
  `pkg/deej/backup.go` (factor a parse-only helper out of `ImportConfig` if needed).

**Interfaces:**
- Consumes: `defaultEditableConfig()`, `BackupConfig(dir)`, `downloadsDir()`, `validateEditableConfig`,
  `config.Save`, `SetAutostart`, `waitForConfigReload`.
- Produces:
  - `const setupDoneMarker = "setup-done"` in the logs folder; `func setupDone() bool`;
    `func markSetupDone() error`; at start: config existed before → `markSetupDone()` if missing (upgrade);
    first run → no marker.
  - `GET /api/setup` → `{"done": bool, "firstRun": bool, "fresh": EditableConfig, "upstream": [UpstreamConfig]}`.
  - `type UpstreamConfig struct { Path string; Sliders [][]string; InvertSliders bool; COMPort string;
    BaudRate int; NoiseReduction string }` (json camelCase).
  - `func findUpstreamConfigs() []UpstreamConfig` (read-only; searches `deej` folders under Program Files and
    Program Files (x86), the exe folder, Downloads, Desktop; skips deej nuts' own config path; a file counts
    only if it parses and has `slider_mapping`).
  - `func readUpstreamConfig(data []byte) (UpstreamConfig, error)`.
  - `POST /api/setup/read` (raw body = YAML file the user chose) → `UpstreamConfig` or error "This file has no
    sliders (slider_mapping)."
  - `POST /api/setup/finish {config, autostart, fresh}` → if `fresh`: `BackupConfig(downloadsDir())` first
    (error → nothing saved); then the same steps as `handleSave`; then `markSetupDone()`. Returns
    `{"backup": path}` when fresh.
  - `POST /api/setup/skip` → `markSetupDone()` only.
  - `/api/state` gets `setupDone bool`.

- [ ] **Step 1: Write failing tests**
  - `TestReadUpstreamConfig`: upstream sample (`slider_mapping: {0: master, 1: [chrome.exe, oldname]}`,
    `com_port: COM4`, `invert_sliders: true`) → Sliders [[master],[chrome.exe,oldname]], COMPort COM4,
    InvertSliders true; YAML without `slider_mapping` → error; `"{{{"` → error.
  - `TestSetupMarkerFirstRunVsUpgrade`: temp working dir; config existed → after start logic `setupDone()` true;
    no config → false.
  - `TestSetupSkipVsCloseLeavesConfig`: with a config file, calling nothing (close) leaves the file bytes and
    marker unchanged; `POST /api/setup/skip` writes only the marker (file bytes unchanged).
  - `TestSetupFinishFreshMakesBackup`: finish with `fresh: true` → a backup zip exists in the given dir and the
    saved config equals the posted config (sliders and port included, not kept from before).
  - `TestAPIMethodsHasSetup`: `apiMethods` has `/api/setup` GET, `/api/setup/read|finish|skip` POST.
- [ ] **Step 2: Run** `go test ./pkg/deej -run "TestReadUpstream|TestSetup|TestAPIMethodsHasSetup"` → FAIL.
- [ ] **Step 3: Implement.** Welcome toast on first run: "Welcome to deej nuts" / "Follow the steps in the
  settings window to set up deej." Make `BackupConfig`'s target dir injectable for the test (parameter
  already exists).
- [ ] **Step 4: Run** `go test ./pkg/deej` → PASS.
- [ ] **Step 5: Commit** "Setup: marker, endpoints, find old deej settings".

### Task 8: Setup guide UI

**Files:**
- Create: `pkg/deej/settings/setup.js`
- Modify: `pkg/deej/settings/index.html` (layer markup + script tag; General: "Run setup again" replaces "Reset
  all settings"), `pkg/deej/settings/app.js` (open the guide on load when `!state.setupDone`; expose the
  slider-target card, port list and flash flow so setup.js can call them), `pkg/deej/settings/style.css`,
  `pkg/deej/settings/search.js` (KEYWORDS for "Run setup again": `setup`, `wizard`, `first time`, `reset`).

**Interfaces:**
- Consumes: `/api/setup*` (Task 7), `/api/live`, `/api/ports`, `/api/detect`, `/api/virtual`, `noBoard` and
  `hotkeys.sliderStart` (Task 1), the flash UI in `flash.js`, `openPickerFor(ctx)`, `dropdown()`, `fader()`.
- Produces: `window.deejSetup.open({rerun: bool})`.

- [ ] **Step 1: Shell.** Layer over the whole window (sidebar hidden), progress dots, footer Back / Skip / Next
  (Finish on the last step), close button + Esc → confirm "Leave setup? Nothing is saved." Steps are an array
  of `{id, title, show(draft, path), render(el, draft), valid?(draft)}`. Content fits without an inner scroll bar
  (the window is the only scroller); works at scale 80-150 and under 760 px. Respect `prefers-reduced-motion`.
- [ ] **Step 2: Re-run screen** (only when `rerun`): "Keep my settings" (draft = current config) / "Start fresh"
  (draft = `fresh` from `/api/setup`, `fresh=true` on finish). First run skips this screen.
- [ ] **Step 3: Path screen.** Three cards (copy below); on re-run the card matching the config is preselected
  (`noBoard` → path 3). Path 1/2 set `draft.noBoard=false`; path 3 sets `noBoard=true`,
  `hotkeys.keyboardSliders=true`. "I have no board yet" links on board steps switch to path 3.
  - "I am new to deej" / "I have a board, or I will build one."
  - "I used deej before" / "My board already runs deej."
  - "No board" / "Control the volume with the keyboard and on the screen."
- [ ] **Step 4: Board steps** (paths 1 and 2): Connect (live status from `/api/live`; "Choose the port"
  disclosure with `/api/ports`; help text after 15 s with no board: "Use a USB cable that can send data. Try
  another USB port."); Check the sliders (one live `fader()` per board value; "Yes, all good" / "No, a slider is
  wrong"; the "no" branch opens the flash flow and returns to this step; "Turn the sliders upside down" sets
  `invertSliders`). Path 2 text for flashing: "Optional: get board lights and other new functions."
- [ ] **Step 5: Path 2 import step.** List `upstream` entries (path + slider targets as app tiles); buttons "Use
  these sliders" (copies sliders, invert, port, baud, noise into the draft), "Choose a file" (file input →
  `POST /api/setup/read`; error text shown, stay on step), "Start empty".
- [ ] **Step 6: Path 3 steps.** How many sliders (1-10, default 3); Your keys (per slider: "Alt+Shift+1 louder,
  Alt+Shift+Q softer" from `keyboardSliderColumns` order `1qaz 2wsx 3edc 4rfv 5tgb 6yhn 7ujm 8ik, 9ol. 0p;/`,
  modifier dropdown, step size; live fader per slider from `/api/live`); When deej starts (same 3 choices as the
  Keyboard page).
- [ ] **Step 7: Shared steps.** What each slider controls (card per slider: name + targets via
  `openPickerFor`; prefill slider 0 = master); Basics (start with Windows on Windows only, volume popup on/off,
  theme + accent; the line "Hearing protection is on. It stops a sudden loud master volume."); Summary → Finish
  → `POST /api/setup/finish` → close layer, reload state. Skip setup (first screen link "Skip setup") →
  `POST /api/setup/skip`.
- [ ] **Step 8: Verify.** `node scripts/test-search.mjs` → PASS. Build, start with an empty temp working dir
  (portable mode: copy `deej.exe` to a temp folder) → the guide opens. Screenshot every step of all 3 paths
  with headless Edge at 885×615 and at scale 150: no inner scroll bar, no horizontal scroll, no cut text.
- [ ] **Step 9: Commit** "Setup guide in the settings window".

### Task 9: Version 2.0.0, changelog, docs, notes

**Files:**
- Modify: `CHANGELOG.md` + copy `pkg/deej/settings/changelog.md` (`TestChangelogCopiesMatch`),
  `docs/USER-GUIDE.md` (setup guide, no-board use), `README.md` (one line about the setup guide and laptop use),
  `knowledge.md` + `handoff.md` (not committed; private).

- [ ] **Step 1:** 2.0.0 changelog section (STE): setup guide on first start and in General; no board mode; drag
  faders in the tray popup; add/remove sliders without a board; keyboard sliders: "When deej starts"; levels
  key mode removed (old setting works as steps); Run setup again replaces Reset all settings.
- [ ] **Step 2:** `go test ./pkg/deej` → PASS; `go vet ./...` clean; build installer + portable with
  `installer/build-installer.sh` version 2.0.0 into `releases/2.0.0/` (and `releases/2.0.0/portable/deej.exe`).
- [ ] **Step 3:** Commit "2.0.0: changelog and docs". Do not tag or push.
