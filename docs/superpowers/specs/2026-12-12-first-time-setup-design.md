# First-time setup guide and no-board use (deej nuts 2.0)

Date: 2026-12-12. Status: design, approved approach A. Target version: 2.0.0 (not pushed until more 2.0 work is done).

## Intent

New users today land in the full settings window with a starter config (slider 0 = master, port auto) and must find
their way alone. 2.0 adds a step-by-step setup guide that runs on the first start and can be run again from
Settings. It asks only for the items that matter and leaves everything else at its default.

The guide serves three kinds of users, picked on its first screen:

1. **New to deej**: has a board (or will build one), never used deej.
2. **New to deej nuts**: used upstream deej; the board already runs deej firmware; may have an old config.
3. **No board**: a laptop or PC with no board, used **long term** with keyboard sliders and on-screen faders.

Path 3 is a real, permanent way to use deej nuts, so 2.0 also polishes board-less use.

## Goals

- First start opens the guide; a user can get from zero to working sliders without opening any settings page.
- Each path asks only what it needs. Every step can be skipped. Nothing is saved until the last step.
- "Run setup again" in Settings > General opens the same guide, with a choice to keep current settings
  (walk through them again) or start fresh (reset all settings, with a backup like today's reset).
- Board-less use works without any "board missing" noise.

## Non-goals

- No custom per-slider key bindings (the fixed 1/Q, 2/W ... columns stay).
- No mouse-wheel volume control (owner: cumbersome).
- No change to firmware, flashing logic, or modes.
- Existing users who upgrade do not get the guide forced on them.

## Anti-goals (a failure even if it works)

- The guide saves half a setup when the user quits in the middle.
- A no-board user sees a grey tray icon, "board not found" lines or toasts, or deej probing COM ports.
- Any start option sets the master volume to 100% by itself (hearing safety).
- The guide drifts from the real settings (two code paths for the same setting).
- A scroll bar inside the guide steps, or "…" on important text (UI rules).

## Constraints (from the project rules)

- All user-facing text in ASD-STE100 Simplified Technical English (~80%), sentence case, no jargon.
- Max one vertical scroll bar (the window), avoid horizontal ones; no "…" on important text.
- UI is plain HTML/CSS/JS embedded with go:embed (`pkg/deej/settings/`), no framework. Use the existing
  components: `fader()`, `draggableFader()`, `dropdown()`, `appTile()`, the app picker (`openPickerFor`), `ICONS`.
- Every platform must keep compiling; tests in untagged files must pass on Linux/macOS CI.
- New `/api/*` endpoints must be added to the `apiMethods` table in `settings_server.go`.
- CHANGELOG.md gets a 2.0.0 section, copied to `pkg/deej/settings/changelog.md`.
- New settings rows get search synonyms in `search.js` `KEYWORDS`.

## Approaches considered

- **A. Full-window layer inside the settings window (picked).** Reuses every existing component and the
  draft-config + Save flow; "run again" just opens the layer. Little new Go.
- B. Separate small wizard window. Needs new window code (sizing, title bar, WebView2 workarounds) and moving
  picker/flash/faders out of the settings page. More work and risk for the same result.
- C. Guided tour over the real pages. Fragile when pages change, conflicts with the scroll-bar rule, cannot
  branch into three paths.

## Design

### When the guide shows

- **First start** (no `config.yaml`, today's `firstRun` in `deej.go`): write the starter config as now, open the
  settings window, and show the guide instead of the welcome toast's "select your apps" hint. Replace the toast
  text with one that points at the guide (or drop the toast; builder's call).
- **Setup state:** file `logs/setup-done` (like the other markers) written when the guide finishes or is skipped
  with "Skip setup". If the window is closed mid-guide, the file is not written and the guide opens again on the
  next manual open of Settings (not on autostart to tray).
- **Upgrades:** a user with an existing `config.yaml` and no marker is treated as done (write the marker at start
  when the config existed before). They can find the guide in General.
- **Run again:** General gets "Run setup again" (next to, and in 2.0 replacing the separate, "Reset all
  settings"). First screen of a re-run asks: **Keep my settings** (guide starts from the current config) or
  **Start fresh** (guide starts from `defaultEditableConfig()`; on finish, the reset backup zip is made in
  Downloads as `/api/reset` does now, then the full config is saved). Start fresh resets everything,
  including sliders and port (today's reset keeps those).

### Guide shell (UI)

- New `settings/setup.js` + CSS in `style.css`. A full-window layer over the settings shell (sidebar hidden),
  one step per screen: title, short text, content, footer with Back / Skip / Next (last step: Finish).
  Progress dots at the top. Esc or a close button asks "Leave setup? Nothing is saved." Fits the window
  without inner scroll bars; content wraps.
- The guide works on a draft `EditableConfig` (same shape the settings page posts to `/api/save`). Finish posts
  it once through the existing save path, then writes the marker (new endpoint `POST /api/setup-done`, or a
  `setupDone` field in `/api/ui-state`; builder's call) and closes the layer to the normal settings window.
- Steps that need live data (board readings, ports) use the existing `/api/live`, `/api/ports`, `/api/detect`.
- Step list is data-driven (array of step objects with `show(draft, path)` predicates), so paths share steps.

### Step 1: pick a path

Three large cards: "I am new to deej" / "I used deej before" / "No board". Card text: short STE lines (example:
"I have a board, or I will build one." / "My board already runs deej." / "Control the volume with the keyboard
and on the screen.").

### Path 1: new to deej

1. **Connect your board.** Ask the user to plug it in. Show live status (searching / found on COMx). Uses
   `com_port: auto`. A "Choose the port" disclosure lists ports for manual pick. Help text if nothing is found
   after ~15 s (cable with data lines, drivers, try another USB port) and a "I have no board yet" link that
   switches to path 3.
2. **Check the sliders.** Show one fader per value the board sends, live. Ask: "Move each slider. Does the right
   one move?" Buttons: "Yes, all good" / "No, a slider is wrong or does not move". The "no" path offers the
   existing Board > Program a board flow (pins picker) inline or as a jump that returns to the guide (builder's
   call; returning to the same step is required). Also offer "Turn upside down" (invert) if top reads 0.
3. **What each slider controls.** One card per slider: name + target picker (same picker as the Sliders page:
   master, apps, categories, mic, system, current app, unmapped). Prefill: slider 0 = master.
4. **Basics** (shared, see below).

### Path 2: new to deej nuts

1. **Bring your old settings.** deej looks for an upstream `config.yaml` in known places (the exe folder of an
   old install under Program Files / Program Files (x86) `deej` folders, the user's Downloads and Desktop;
   builder picks the exact list, read-only) and lists what it found with its slider mapping. Choices: "Use
   these sliders" (copies `slider_mapping`, `invert_sliders`, `com_port`, `baud_rate`, `noise_reduction` into
   the draft), "Choose a file" (uses the existing import parsing for YAML), or "Start empty".
2. **Connect your board** and **Check the sliders**, as path 1. Flashing is offered as optional
   ("Get board lights and other new functions") and never required, because upstream firmware works.
3. **What each slider controls** (prefilled from the import).
4. **Basics.**

### Path 3: no board

1. **How many sliders.** 1 to 10 (max is the keyboard columns, `keyboardSliderColumns`). Default 3.
2. **What each slider controls.** As path 1 step 3, for the chosen count. Prefill: slider 0 = master.
3. **Your keys.** Shows each slider with its up/down keys (for example "Alt+Shift+1 louder, Alt+Shift+Q
   softer"), the modifier choice (existing `slider_modifiers` options) and step size (existing `slider_step`).
   A small live test: pressing a key moves the fader on screen.
4. **When deej starts** (new setting, below).
5. **Basics.**
   Finishing path 3 sets `no_board: true` and `hotkeys.keyboard_sliders: true`.

### Basics (end of every path)

- Start with Windows (existing autostart toggle; Windows only, hidden elsewhere).
- Volume popup on/off (existing `automations.volume_overlay`).
- Theme and accent (existing appearance controls).
- One line, no question: "Hearing protection is on. It stops a sudden loud master volume." (Do not ask.)
- Summary of the choices, then Finish.

All other settings keep their defaults.

## No-board polish (2.0)

### `no_board` setting

- New top-level config key `no_board` (bool, default false). Shown on the Board page as "I have no board" and
  set by path 3.
- While on: deej does not start serial probing or reconnect loops (no port opening at all), the tray icon uses
  the normal (not grey) icon, no "board not found" status in the quick popup, settings header or tray tooltip,
  no board-related toasts, and keyboard sliders are active (`keyboardSlidersOn()` treats no_board as "no board
  connected"). Board page sections that need a board are hidden or shown as "Off: no board" (builder's call on
  layout).
- **Board shows up:** while `no_board` is on, deej still watches device-change events (no port opening). When a
  new serial port appears that looks like a board (known Arduino USB VID/PID from the existing port list
  data), show one toast per port: "A board is connected. Use it?" Clicking opens Settings > Board with a "Use my
  board" button that sets `no_board: false`. deej never switches on its own.
- Turning `no_board` off restores today's behavior exactly.

### Number of sliders without a board

- The Sliders page gets "Add slider" and "Remove slider" (remove = last slider) when no board is connected
  (and always when `no_board`). Count = highest index in `slider_mapping` + 1, max 10 (keyboard columns).
  With a board connected, the board's count rules as today.

### Draggable faders in the quick popup

- When `no_board` is on (or keyboard sliders are on and no board is connected), the quick popup faders are
  draggable and set the slider through `POST /api/virtual` (exists; calls `InjectValue`). Same component as
  the settings test sliders (`draggableFader`). The popup must still never scroll.

### Keyboard keys: steps only

- Remove the "levels" mode (100/75/50/25%). `slider_keys: levels` in an old config is read as `steps`. Remove the
  UI choice, the `keyboardSliderLevels` code path, and update the config comment in `config_writer.go`.
  The key stays readable for old configs; the writer stops writing it (builder's call: drop or keep writing
  `steps`).

### "When deej starts" for keyboard sliders

- New key `hotkeys.slider_start`: `current` (default, today's behavior: steps start from each app's current
  volume, nothing is set at start), `remember`, or `full`.
- Applies only while keyboard sliders are active (no board connected or `no_board`).
- **remember:** deej stores the virtual position of each slider (file `logs/keyboard_sliders.json`, written
  with a short debounce after changes, not on every key repeat) and sets them again at start with the normal
  smooth ramp (`ramp_seconds`).
- **full:** at start every slider whose targets do not include `master` is set to 100% (ramped). A slider with
  `master` keeps its current volume. The UI text says so ("Master is not changed").
- UI: Keyboard page row "When deej starts" with a dropdown: "Use the current volume" / "Use the last
  positions" / "Set apps to 100%". Also in guide path 3.

## Testing

- Go unit tests (untagged, OS-neutral): `no_board` and `slider_start` parse/write round trip; `slider_keys:
  levels` reads as steps; `full` start skips master targets; remember file write/read; setup marker logic
  (first run vs upgrade); start-fresh reset resets sliders and port; `apiMethods` has the new endpoints.
- Search tests (`node scripts/test-search.mjs`) still pass; new rows indexed.
- UI checks with headless Edge screenshots of each guide step at default and large scale (no inner scroll bar,
  no horizontal scroll).
- By hand (owner): fresh install path 1 with the Micro; path 3 on the PC with the board unplugged (no probing in
  the log, normal tray icon, keys work, popup faders drag); plug the board in with no_board on -> one toast.

## Decisions after the builder check (designer's calls)

1. **One write at Finish.** Start fresh makes the backup zip and resets only at Finish, in the same save as the
   rest of the draft (`/api/save` with a `reset` flag, or a new endpoint; the draft already starts from
   `defaultEditableConfig()`). Leaving the guide at any point writes nothing and makes no backup. `no_board`,
   `slider_start` and the slider mapping go in that one write; the setup-done marker is written right after it.
2. **Board watch while `no_board` is on:** Windows uses the existing device-change hook (`watchDeviceChange`,
   no port opening). Linux/macOS: poll the port list (enumeration only, never open) every 5 s. A "board" =
   `PortInfo.Likely` (existing `knownArduinoVIDs` + product-name checks in `ports.go`); no new VID list.
   One toast per port per run.
3. **Import in path 2:** values found fill the draft; anything the user changes later in the guide wins. A file
   that does not parse or has no `slider_mapping` shows the existing import error and stays on the step.
   Unknown targets are kept as typed (deej treats them as app names, as upstream did).
4. **Re-run:** always shows the three path cards, with the card that matches the current config preselected
   (`no_board` on = path 3). Finishing path 1 or 2 sets `no_board: false`; path 3 sets it true.
5. **Remember:** positions stored by slider index; entries above the current slider count are ignored; a
   changed mapping still gets the stored position. Like `full`, `remember` never sets a slider whose targets
   include `master` (Windows keeps the master volume by itself, and this keeps the hearing-safety rule simple).
6. **First start launched by autostart:** today's rule stays (an autostarted tray-only start does not open the
   window). The marker is missing, so the guide opens the next time the user opens Settings.
7. **Downgrade safety:** keep writing `slider_keys: steps`; new keys (`no_board`, `hotkeys.slider_start`) are
   ignored by 1.x, so a 2.0 config still loads in 1.9.x.

## Left to the builder

- Exact visual layout of guide screens and progress dots (follow the existing design tokens and motion).
- Whether the setup-done state is a file marker endpoint or a ui-state field.
- Inline flashing vs jump-and-return in "Check the sliders" (return to the same step is required).
- The exact list of places searched for an upstream config.
- Debounce timing for the remember file.
- How board-only sections on the Board page look while `no_board` is on.
