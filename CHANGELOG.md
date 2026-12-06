# Changelog

All changes to this deej fork, newest first. The settings window shows this list in General >
What is new. Keep a copy in `pkg/deej/settings/changelog.md` (a test makes sure that they are the same).

## 1.5.0 (2026-12-06)

- New name: deej nuts. Just twist the knob or slide it in.
- deej nuts connects to the board much faster. After "Find my board" it connected 3 seconds later; now in less than 0.1 seconds. When you connect the board again, deej nuts connects in about 0.3 seconds, not after up to 3 seconds.
- When you connect the board to a different USB port, deej nuts finds it on the new COM port and connects. You do not have to change the port in the settings.
- New: program a board from Board > Program a board (Arduino Micro, Leonardo, Uno and Nano, 1 to 6 sliders). You do not need the Arduino IDE. A warning shows before deej nuts erases the board.
- Smooth volume: you can set the ramp time (0.5 to 10 seconds). New option: when the board would make an app louder, deej nuts waits until you move that slider. A notification tells you when the board changes the volume.
- Keyboard sliders: a key push up now goes up each time. Before, only the first push went up. The step size is now in volume percent.
- Keyboard sliders: new default keys Alt + Shift with steps of 5%. The list shows only modifier keys that work well.
- Sliders page: new simple view (the default) that shows only the sliders. Use "Full" to change what each slider controls. All sliders have the same length.
- Apps that are not open now also show their icon (from the Start menu, installed programs and game libraries). Apps without an icon show their first letter.
- The tray icon is grey when no board is connected.
- The tray menu (right-click) is smaller, opens next to the pointer and has switches for volume control, volume popup, keyboard sliders and testing mode.
- New: a start screen shows when deej nuts takes more than 3 seconds to start. You can turn it off in General.
- Notifications show the correct logo.
- The quick settings popup does not flash when you close a section.
- Every slider (also board health and the size setting) has the same rectangular knob.
- What is new: each version is closed. Click a version to see its changes.
- Less text that only repeats a heading or an icon.

## 1.4.0 (2026-12-06)

- The slider cards show the icon of each app, not the name of its .exe file. Put the pointer on an icon to see the name.
- Important text is not cut off with "…". Long text goes onto a second line.
- Fewer scroll bars. The slider cards stay on one row when the window has space, and go onto a second row when it does not. The menu on a narrow window goes onto two rows.
- Each slider no longer has its own curve, dead zone and invert. The settings in "How all sliders respond" apply to all sliders.
- The Windows title bar of the settings window has the colors of the theme you select.
- The on-screen volume popup shows a row for each slider that moves. When you move two sliders at the same time, you see both.
- The quick settings popup gets wider when you increase the interface size.
- Fixes for the layout at large interface sizes and in small windows.
- New: this list of changes in General > What is new.
- The quick settings popup: only the sliders are open the first time. Quick settings and new apps start closed. The sliders section is always open.
- The quick settings popup no longer has the large "Volume control on" banner. To turn volume control on or off, right-click the tray icon.
- The bottom of the quick settings popup no longer moves up and down when you open or close a section.
- New tray menu (right-click the tray icon) in the colors of your theme, with a switch to turn volume control on and off.
- You set the name of a slider in one place only: at the top of its card on the Sliders page. The Volume popup page no longer has a list of names.
- Page titles stay at the top of the settings window when you scroll.
- You can make the menu on the left smaller, to show only icons. In a small window, the menu becomes smaller automatically. It no longer moves to the top.
- Tooltips have the colors of the app.

## 1.3.2 (2026-12-05)

- Vertical sliders show on one row, like on the board.
- A slider card does not change size when the slider moves.
- The slider knobs are rectangles with round ends, like the app icon.
- Touch screen mode works correctly. Before, a touch could select the wrong item.

## 1.3.1 (2026-12-05)

- The sliders show as vertical faders with a knob, like on most deej boards. To use horizontal sliders, go to Appearance > Layout.
- The quick settings popup closes when you click out of it. It does not scroll. Its sections open and close, and it remembers which sections are closed.
- The popup does not crash when you close the settings window first.
- Animations in the settings window and in the popup.
- Touch screen mode (Appearance > Layout) makes items easier to touch.
- Keyboard sliders: small steps (1, 2, 5 or 10%) that continue while you hold the key, or the old fixed levels. You can select the modifier keys. deej does not let you use combinations that Windows uses.
- The settings window has only one scroll bar.
- Clearer text in all of the app.
- Settings from an old deej install move to the new location automatically.
- A clear message when a different program uses the port of your board.
- The installer has the new deej icon.

## 1.3.0

- New design for the settings window: a menu on the side, themes (system, light, dark, midnight), accent color and interface size.
- Quick settings popup from the tray icon.
- Names for sliders. The names show in the volume popup.
- Select where the volume popup shows on the screen.
- Volume curves (linear, log, exp), dead zone and invert.
- Board health: updates per second, bad data and disconnects, with warnings in plain words.
- Testing mode reads the board but does not change the volume. On-screen sliders let you try deej without a board.
- Keyboard shortcut to pause deej, and keyboard sliders.
- Backup and restore of your settings.
- deej looks for updates on GitHub and can install them.
- deej can follow the Windows default audio device.
- The uninstaller can also remove your settings.
- Builds for macOS and for new Linux versions.

## 1.2.0

- Automatic, Ask me or Off for each app category (games, music, voice chat, browsers).
- deej remembers your answers about new apps.
- Volume memory, and smooth volume changes after the board connects again.
- Optional on-screen volume popup when you move a slider.

## 1.1.0

- Windows installer. deej goes into Program Files and keeps your settings in your user folder.
- Only one deej runs at a time.
- Category sliders: all games, all music players, all voice chat apps or all browsers on one slider.
- New games join their slider automatically.
- When you add Spotify, deej offers to add the other music players too.

## 1.0.0

- Settings window: select apps for each slider from a list of running apps, or select an .exe file.
- List of COM ports and "Find my board". The port can also be automatic.
- deej connects to the board again automatically.
- deej looks for new audio apps at a regular interval.
- Start deej with Windows.
- Saving keeps the comments in config.yaml.
- deej makes a config file on the first start.
