# Changelog

All changes to this deej fork, newest first. The settings window shows this list in General >
What is new. Keep a copy in `pkg/deej/settings/changelog.md` (a test makes sure that they are the same).

## 2.3.0 (2026-12-19)

- New: push-to-talk. Hold a key to turn on the microphone (Keyboard page). Push-to-mute does the opposite: hold the key to mute the microphone. When you turn it off or close deej, the microphone gets its old state back.
- New: add the app in front to a slider. Use a shortcut, or click "Add the app in front to a slider" in the tray menu. Select the slider on the Keyboard page.
- Fixed: deej uses less power when it does nothing. It now looks for the app in front only when the window in front changes.
- Fixed: a crash that could occur after deej ran for a long time with a "current app" slider.

## 2.2.1 (2026-12-19)

- Fixed: in 2.2.0, deej stopped (crashed) when the volume popup came on the screen. Update to 2.2.1.
- Fixed: closing the connection to OBS can no longer wait for many seconds.
- Fixed: deej finds Voicemeeter when you install it while deej runs.
- Fixed: a rare problem when two Program a board requests came at the same time.
- Fixed: deej now finds a lost connection to OBS and connects again.
- Fixed: Voicemeeter changes no longer slow down the sliders.
- Fixed: deej checks the Other apps settings in config.yaml when it starts, and ignores wrong entries.
- Fixed: two microphones with the same name now each get their own slider target.

## 2.2.0 (2026-12-19)

- New: Other apps page. Sliders can control OBS sources and Voicemeeter strips and buses. Sliders can also send their value to other programs and devices (HTTP, MQTT or OSC), for example smart lights or Home Assistant.
- New: choose the microphone that a slider controls. A shortcut and a tray menu item mute and unmute the microphone.
- New: Apps on other speakers. Send an app to other speakers or headphones (Settings > Sound output).
- New: Import a deej config (General > Backup). Use the sliders and port from the original deej.
- New: the volume popup has a size, opacity and time on screen.
- New: Program a board has a Lights choice. On Micro and Leonardo boards, the TX and RX lights now flash only when you move a slider. On Uno and Nano boards, the USB chip controls these lights.
- New: click the connection status (for example "Looking for your board") to open the Board page.
- Fixed: deej connected to a port that sent no data (another device, or the old port of the board) and stayed there. Now deej looks for the board again after 5 seconds without data.
- Fixed: when deej starts with Windows before the sound system is ready, deej tries again. Before, the sliders did not control the apps.
- Fixed: deej reads config.yaml in only one place at a time. Before, a change to the file could cause wrong settings or a crash.

## 2.1.2 (2026-12-15)

- Fixed: Windows Defender can stop deej with a false virus alert. deej.exe now has full file details (name, company, version) and a better manifest.
- Fixed: deej does not change its start-with-Windows entry when it only reads it.

## 2.1.1 (2026-12-13)

- New: Board > Program a board finds a board that waits in its bootloader (an Arduino Micro or Leonardo with no program). A note tells you the port, the port shows "(bootloader)", and deej selects it for you. Program it to use it with deej.
- Fix: hearing protection. When an app opens, deej sets it to its slider's position. Before, deej did this also for a slider that waits for you to confirm it, so a new app could get too loud. Now a slider that waits does not change new apps, and a slider that was not confirmed in time can only make new apps quieter.

## 2.1.0 (2026-12-13)

- New: the deej board program (Board > Program a board) sends data only when a slider moves. When no slider moves, it sends the values one time each second. This makes deej use less processor time. Program your board again to get this. Older board programs continue to work.
- Changed: the board health warning "The board sends data slowly" shows only when a slider moves. A board that sends only when a slider moves does not cause this warning.

## 2.0.2 (2026-12-13)

- Fix: an installed deej that started in a folder with a config.yaml (for example from a terminal or a shortcut with "Start in" set) used that config, not your settings. Now an installed deej always uses your settings in %APPDATA%\deej. A portable deej works as before.

## 2.0.1 (2026-12-13)

- Fix: on the Sliders page (Full view), the box that suggests to follow all games, music players and so on was too narrow. Long app names were cut off, and the button went out of the card. Now the box uses the full width of the card.

## 2.0.0 (2026-12-13)

- New: a setup guide opens on the first start. It has three paths: new to deej, used deej before (it can bring the sliders of the original deej), and no board. Every step can be skipped. Nothing is saved until you select Finish.
- New: General > Run setup again. You can keep your settings or start fresh (deej makes a backup in Downloads first). It replaces Reset all settings.
- New: no board mode (Board > I have no board), for a laptop or a PC without a board. deej does not look for a board, the tray icon stays normal, and no "board not found" messages show. When you connect a board, a message tells you how to use it.
- New: without a board, you can drag the sliders in the tray popup.
- New: Add slider and Remove slider buttons on the Sliders page. Without a board you can have up to 10 sliders.
- New: Keyboard > When deej starts: use the current volume, use the last positions, or set apps to 100% (master does not change).
- Removed: the keyboard mode that set 100/75/50/25%. The keys now always move a slider up or down in steps. An old setting works as steps.
- Fix: a category set to Off in Apps (for example games: off) worked as Auto. The same occurred for the percent in the volume popup set to On or Off.
- Fix: a first start and a reset wrote 0 for the end zones of the mode selector slider. The correct value is 15.
- Fix: deej closed when Windows did not accept a change to the tray icon or its tooltip (for example while Windows Explorer was busy). Now deej tries again after 2 seconds.
- Fix: after a hand edit with an unknown value (for example noise_reduction: High), deej could not save settings. Now deej reads letter case correctly and uses the default for an unknown value.
- Changed: deej does less work in the background. While deej is paused, it does not scan the audio apps and checks the modes less often. Without a board, it looks for the board less often (Windows tells deej when a device connects). With no board mode off, the board watcher does not run.
- Changed: the settings window tells you which settings apply only the next time deej starts.
- Changed: newer parts and a newer Go version for the builds, with security fixes.

## 1.9.6 (2026-12-12)

- Changed: the level meter is now a darker shadow inside each slider, not a green bar next to it. The shadow fills the colored part of the slider from the bottom. Its height shows how loud the apps of the slider are now.

## 1.9.5 (2026-12-12)

- Fix: when you connected the board to a different USB port, deej found it only after about 1 minute. Now deej finds it in a few seconds. The cause: Windows shows the new port a moment before the port can open. deej tried once, could not open the port, and then waited 1 minute before it tried again.
- Changed: when deej cannot find the board, the log tells why for each port.

## 1.9.4 (2026-12-12)

- Fix: deej sometimes kept the board port locked after it stopped using it. Then deej showed "Access is denied" and Program a board showed "Serial port busy" until you closed deej. This occurred with a board program that does not read data from deej (for example the original deej program). Now each write to the board stops after 0.5 seconds, and deej frees the port fully when it closes it.

## 1.9.3 (2026-12-12)

- New: Program a board has a pin for each slider. Select the pin that each slider is connected to (A0, A1 and so on). Before, deej always used A0 to A4, and a slider on another pin did not work after you programmed the board.
- New: before deej erases the board, it reads the pins of the program on the board. If they are different from the pins that you selected, deej stops and writes nothing. Then select "Use the pins of my board" or "Keep my pins".
- The firmware for 1 slider reads only pin A0.

## 1.9.2 (2026-12-12)

- Fix: programming an Arduino Micro, Leonardo or Pro Micro stopped at "Erasing the board" with "The board did not answer". The board needs about 2 seconds to erase, and deej waited only 1.5 seconds. Now deej waits up to 15 seconds for the erase.
- If this error stopped your board, it waits in its bootloader on a different port. Select that port in Board > Program a board and program it again.
- Changed: deej writes one log line when a board job stops, with the result.
- Changed: Program a board shows the result immediately. Before, it showed "running" for up to 30 seconds more while deej looked for the board.

## 1.9.1 (2026-12-12)

- Changed: the slider confirm popup shows less. It shows only for the Master volume, and only if the Master volume must go up by 30% or more after the board connects.
- Changed: app sliders do not ask for a confirm. An app cannot be louder than the Master volume, so app sliders go up slowly.

## 1.9.0 (2026-12-12)

- New: more popup looks. The popup can now look like Windows 11, Windows 10, macOS, classic macOS, GNOME, KDE Plasma, Cinnamon or Steam Gaming Mode. Pick one in Settings > Popup and safety > Look.
- New: Auto look. This is the default. deej picks the look of your system.
- New: Position "Like the look". The popup shows where your system shows its own volume popup. The nine positions still work.
- New: Show the percent. Pick Like the look, Always or Never.
- New: the accent color can follow the accent color of Windows. This is the default for a new setup.
- Your earlier look names still work: Mac style is now macOS, Windows style is now Windows 11, and Linux style is now GNOME.

## 1.8.0 (2026-12-11)

- New: popup looks. Pick deej, Mac style, Windows style or Linux style in Settings > Popup and safety.

## 1.7.1 (2026-12-11)

- Fix: the level meters were too thin and too faint to see. Now each slider has a green bar next to it. The bar uses a decibel scale, like a VU meter, so normal listening levels show clearly.

## 1.7.0 (2026-12-11)

- New: level meters. A thin line on each slider shows how loud its apps are now. You see it on the Sliders page and in the quick popup. deej reads the levels only while one of these windows is open.
- New: smoothing presets in the Connection card. Pick Instant, Smooth or Heavy to set the noise filter and the ramp time together. Pick Custom to set them yourself.
- New: Undo last save. After you save, you can put back your earlier settings. When you open the window again within 15 minutes, the Undo bar shows again.
- New: Settings > Popup and safety > Show the popup on. Pick the monitor for the volume popup, or let it follow the window that you use. If the monitor is not connected, the popup shows on the screen with the active window.
- Fix: the volume popup does not flicker when you move a slider.
- Apps with many audio sessions, for example Discord and browsers, show one time in the list of apps that are not on a slider.
- deej ignores closed audio sessions when it looks for apps again.

## 1.6.1 (2026-12-11)

- Fix: deej now remembers the volume of apps that a mode lowered. If you close deej while a mode is on, the apps get their old volume back at the next start. An app that is not open yet gets its volume back when it opens.
- Fix: when deej starts with a mode that sets a sound output, deej now selects that output.
- Fix: the quick popup (click on the tray icon) now shows the slider names and apps of the active mode.
- Fix: in Settings > Popup and safety, the list shows the new slider name at once after you rename a slider.
- Start with Windows: deej now writes its startup entry only when you turn the option on (in Settings or in the installer). It does not change the entry by itself at start. This can stop false alarms from Windows Security.
- deej uses less power when it is idle. When the board is not connected, deej looks for it less often, and it reconnects at once when you plug it in.

## 1.6.0 (2026-12-11)

- New: modes. A mode changes your setup for one task, for example Gaming, Focus, Call or Night. Settings > Modes.
- A mode can set a maximum volume for apps and app groups. For example, Gaming keeps music at 30% or less, and Focus keeps chat and system sounds low. The limits also work for apps that are not on a slider. When the mode stops, these apps get their old volume back.
- A mode can put other apps on a slider, change slider names and select a sound output.
- Ready-made modes to start from: Focus, Gaming, Call, Night, Movie and Stream.
- Mode slider: set a slider to "Mode selector". Each part of its travel selects one mode. The top is Default. The quick popup shows the active mode next to this slider. The top and bottom parts are shorter, because most sliders reach their end value before the end of their travel. You can change how much on the slider card.
- The mode slider card shows each part of the slider as a step next to the slider. The step that the slider is in is highlighted.
- All slider cards on the Sliders page are now the same size.
- Volume popup: show all sliders when you move one, or only the slider that you move. Show the sliders in rows or in columns, and set the space between them. If you have a mode slider, the popup shows the active mode and its steps. Settings > Popup and safety.
- Each slider can have a short name for the popup, for example G for Gaming. You can also hide a slider from the popup.
- Change the mode from the tray menu, the quick popup or a shortcut per mode.
- New shortcuts for the next mode and the previous mode. They go round: Default, each mode, then Default again. Settings > Keyboard.
- When a board connects, the mode slider selects the mode that matches its position. A settings reload does not change the mode.
- Keyboard sliders: when a keyboard slider is the mode selector, each key push moves one mode.
- Keyboard sliders are off while a board is connected. They work again when you unplug the board. The setting does not change.
- A mode can start when one of its apps is in focus, for example a game. When all its apps close, deej goes back to Default. When you select a mode yourself, it stays locked until you select Default.
- When a mode makes an app louder, the volume goes up slowly. A lower volume applies at once.
- New: switch the sound output (for example speakers and headphones) from the tray menu or with a shortcut. Windows only. Settings > Keyboard.
- Installer: new Clean install options. Remove the old program files and caches, reset your settings (deej keeps a copy first) or remove the old logs. All are off unless you select them, so a normal install keeps your setup.
- Uninstaller: select what to remove: your settings, the logs, or the board program backups. Your settings stay unless you select them.
- New: Copy diagnostics in General > Help. It copies a report for bug reports. Your user name and folders are hidden.
- New: Board lights in Board. Turn off the lights on the board, or let the L light blink to show the mode. Put the new board program on your board first (Program a board).
- Program a board now saves a copy of the program on your board first. You can restore it later, or put your own .hex file on the board.
- deej now also writes a crash log for errors deep inside Windows calls. Before, these errors closed deej without a log.
- deej no longer keeps a few audio objects after an error while it reads the audio apps, and a closed board port no longer keeps a waiting task. The memory of the settings window goes back to Windows after you close it. While deej waits for a board, it uses approximately 80% less CPU.

## 1.5.2 (2026-12-10)

- Clean build: all the code was checked and cleaned up. Unused code and styles are removed. deej works the same as in 1.5.1.

## 1.5.1 (2026-12-10)

- Linux and macOS builds work again. In 1.5.0 they did not build.
- Restore a backup: deej now checks the file first. A file without a valid slider list, port or baud rate is not used, and your settings stay the same. Before, a bad file replaced your settings.
- When deej stops because of an error anywhere in the app, it now writes a crash log. Before, some errors closed deej without a log.
- The board connection can no longer open two times at once (for example after the PC wakes up).
- The config file is easier to read: comment lines are no longer separated by empty lines. deej cleans up your file the next time you save.
- The settings window checks values before it saves them (baud rate, at least one slider, pause shortcut).
- The settings page shows the new values directly after you save.
- Small safety fixes in the settings window connection: size limits, strict value checks and only GitHub links open.
- More game icons: games deep in their folders (for example Unreal games), apps in your user programs folder, and games with a different start file now show their icon.
- Search puts the best match first (for example "logs" finds the logs folder, "port" finds the board port).
- The red buttons (Reset all settings, Uninstall) are easier to read.

## 1.5.0 (2026-12-10)

- Start with Windows works again after you remove deej and install it again. Before, the installer option did nothing on the second install.
- deej repairs its start entry when it starts: when the old deej.exe is gone, or when the entry is from an old version.
- When you turn off deej in Task Manager > Startup apps, the settings window now shows start with Windows as off.
- When you close the settings window with changes that are not saved, deej asks: Save, Do not save or Cancel. Before, the changes were lost.
- The first time you close the settings window, a message tells you that deej is still on in the tray.
- The tray icon comes back when Windows Explorer starts again. Before, deej kept on running, but you could not see it.
- After the PC wakes up from sleep, deej connects to the board again and finds the audio apps again.
- The tray tooltip shows "paused" when deej is paused.
- When deej stops because of an error, it now writes a crash log. Only the 5 newest crash logs are kept.
- New: General > Notifications > Show notifications turns off all messages from deej.
- One save shows no "Configuration loaded again" message. Before, it showed two.
- Updates: each new version shows its message one time only. New: Skip this version.
- New: General > Help, with the user guide, a link to report a problem, and a button that opens the logs folder.
- New: General > Reset all settings. deej makes a backup first. Your sliders, their names and the board port stay the same.
- New default values: deej finds the board port itself when the config has no port. A new app that joins a slider shows no message (you can turn this on in Apps).
- The first config file has only one slider (master volume) and all settings with their default values.

## 1.4.6 (2026-12-06)

- deej now looks for updates in the new GitHub repository MaceUmbrella/deejnuts.
- New user guide (docs/USER-GUIDE.md): install steps, daily use and answers about each setting.
- The README has a warning: this fork is early software and is not much tested.

## 1.4.5 (2026-12-06)

- deej uses fewer system resources. Before, each check for new audio apps (every 10 seconds) left open handles behind. After one day, deej held tens of thousands of handles. Now the number stays the same.
- The check for new audio apps is faster and uses less memory.
- Each line from the board uses approximately 8 times less work. deej reads the board in small groups of lines, so it wakes up less often. When deej is in the tray, it uses half the processor time.
- When the settings window is minimized, it stops all updates until you open it again.
- The tray icon changes when the board connects or disconnects. deej does not check every second.
- The log file starts again at each start. The log of the run before is kept as deej-previous-run.log.

## 1.4.4 (2026-12-06)

- Hearing protection: the popup that tells you to move the slider up and down now shows. In 1.4.3 the slider waited, but the popup did not show.
- The hearing protection settings are on the volume popup page.
- Settings are in a more logical order. Each setting is in one place.
- New: search the settings (Ctrl + F). Search also finds settings when you make a typing error.

## 1.4.3 (2026-12-06)

- Hearing protection works now. When the board connects and a slider would make an app louder, the volume stays low. A popup at the volume popup position tells you which slider to move. Move it up and down, and the volume goes up slowly to the slider. This is on by default.
- Before, a small slider movement stopped the slow volume increase and the volume jumped to the slider.
- No white window flashes when the quick settings popup or the tray menu opens.
- Keyboard sliders start from the real volume of the apps, not from 0%. The default step is 5%.
- When the board moves to a different COM port, the notification shows only one time.

## 1.4.2 (2026-12-06)

- You can set how long deej nuts waits before it shows the start screen (0 to 10 seconds, default 2).
- New: "Start in the system tray" in General. When Windows starts deej nuts, no window opens.
- Header: the version shows next to the name, above the slogan.
- The tray menu has no empty space at the bottom.

## 1.4.1 (2026-12-06)

- New name: deej nuts. Just twist the knob or slide it in.
- Faster connection: after "Find my board", less than 0.1 seconds (before: 3 seconds). When you connect the board again, deej nuts connects at once.
- When you connect the board to a different USB port, deej nuts finds the new COM port.
- New: Board > Program a board writes the deej program to an Arduino Micro, Leonardo, Uno or Nano (1 to 6 sliders). You do not need the Arduino IDE.
- Smooth volume: set the ramp time (0.5 to 10 seconds). Optional: a louder volume waits until you move the slider. A notification tells you when the board changes the volume.
- Keyboard sliders: repeated key pushes now go up each time. New defaults: Alt + Shift, steps of 5%. Only modifier keys that work well show.
- Sliders page: a simple view (default) shows only the sliders. All sliders have the same length.
- Apps that are not open show their icon. Apps without an icon show their first letter.
- The tray icon is grey when no board is connected.
- The tray menu is smaller, opens at the pointer and has quick switches.
- A start screen shows when deej nuts takes more than 3 seconds to start.
- Notifications show the correct logo. The quick settings popup does not flash.
- All sliders have the same rectangular knob.
- What is new: click a version to see its changes.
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
