# deej nuts

*just twist the knob or slide it in*

> **Warning: early software, not much tested.** Claude Code (an AI coding tool) wrote almost all of this fork. A person tested it by hand on only one Windows PC with one board. Expect bugs. Use it at your own risk. Make a backup of your settings (General > Backup) before you update.

[User guide](docs/USER-GUIDE.md) · [Download](../../releases/latest) · [Build it yourself](docs/BUILDING.md) · [Changelog](CHANGELOG.md)

deej nuts is a fork of [deej by omriharel](https://github.com/omriharel/deej). The license is MIT. The original copyright stays (see [LICENSE](LICENSE)).

![Settings window](docs/assets/settings.png)

## Contents

- [What it does](#what-it-does)
- [Features](#features)
- [Platforms](#platforms)
- [Install](#install)
- [Configuration](#configuration)
- [Hardware](#hardware)
- [Build from source](#build-from-source)
- [License](#license)

## What it does

deej nuts lets you control the volume of your PC with real sliders or knobs. A small Arduino board reads the sliders and sends the values to the PC over USB. The program sets the volume of the master output, the microphone, single apps or groups of apps. A settings window lets you set up everything without a text editor.

## Features

### Sliders and apps

- One slider can control the master volume, the microphone, the system sounds, the current app, all apps that are not mapped, or one or more named apps.
- Category sliders: games, music, voice and browsers. New games join the games slider by themselves.
- An app picker shows the running apps (apps that play audio first). You can also browse for an .exe file or type a name.
- App icons show on the slider cards, also for apps that do not run now.
- Slider names, a curve (linear, log, exp), a dead zone and invert are available. The curve, dead zone and invert are global settings. They apply to all sliders.
- Sessions refresh by themselves, so new apps work with no restart.
- Option: follow the default audio device.

### Automations

- Each category has a mode: auto, ask or off.
- deej nuts remembers your choices.
- It can tell you about new apps, suggest other apps that fit (for example, other music players when you add Spotify), and match new apps to a slider.
- Volume memory: new apps start at the volume of their slider.
- A smooth volume ramp when the board connects. You set the ramp time (0.5 to 10 seconds).

### Safety

- Hearing protection (on by default): when the board connects, a slider that would make an app much louder is locked. A popup asks you to move the slider up and down to confirm. Then the volume ramps up. If you do nothing for 60 seconds, the volume stays low.
- With hearing protection and the ramp both off, a toast tells you when the volume changed fast.

### Settings app and tray

- A setup guide on the first start. It also works on a laptop without a board.
- A settings window with a side menu (it can collapse to icons), sticky page headers, themed tooltips and a fuzzy search.
- Pages: Sliders, Apps, Popup and safety, Board, Keyboard, Appearance and General.
- A tray icon (grey when no board is connected) with a compact menu at the cursor. The menu has a volume control switch.
- A quick settings popup from the tray. It closes when you click away and never scrolls.
- An on-screen volume popup (optional). It shows one row for each slider that moves. You can choose its position.
- Backup and import of your settings.
- Changelog in General > What is new.

### Keyboard

- Pause hotkey (default Ctrl+Shift+Alt+P). You can turn it off.
- Keyboard sliders (optional): change the volume with keys in steps. You choose the modifier keys and what the sliders do when deej starts.

### Other apps and audio

- Sliders can control OBS inputs and Voicemeeter strips and buses.
- Sliders can send their value to other programs and devices (HTTP, MQTT or OSC), for example smart lights.
- A slider can control one microphone. A shortcut and a tray item mute the microphone.
- Apps can play on other speakers or headphones.
- Import the sliders and port of the original deej.

See the [user guide](docs/USER-GUIDE.md) for the steps.

### Board tools

- Port list and "Find my board". The `com_port: auto` setting finds the board by itself.
- Fast connect and automatic reconnect. A new port is found after you replug the board.
- Board health and a testing mode. On-screen test sliders work with no board.
- Program a board: put the sketch on the board for you.
- One toast for each new COM port. A clear message shows when the port is busy.

### Install and updates

- Windows installer (to Program Files) and a portable exe.
- Start with Windows. Option: start in the system tray (`--autostart`). A start screen shows on slow starts (delay 0 to 10 seconds).
- Only one copy runs at a time.
- Update check against GitHub releases.
- Old config files from the original deej migrate by themselves.
- Option: remove your settings when you uninstall.

### Look and feel

- Themes: system, light, dark and midnight. You choose the accent color and the scale (80 to 150 percent). The window scales with its size.
- Vertical faders with pill knobs. A horizontal layout and a simple slider view are available.
- Touch screen mode with larger hit areas.
- Themed Windows title bar and vector icons.

## Platforms

- **Windows 10 and 11:** the main target. The settings window uses WebView2, which is built into these systems.
- **Linux:** works. The settings open in your browser.
- **macOS:** experimental (master and mic only). It has not been built or tested yet.

## Install

1. Open the [latest release](../../releases/latest).
2. Download the installer `deej-setup-<version>.exe`, or the portable `deej-<version>-portable.zip`.
3. Run the installer, or unzip the portable file and run `deej.exe`.

The installer is not code-signed. Windows SmartScreen can show a warning. Click "More info", then "Run anyway".

The portable exe needs no install. Put it in a folder and run it. Installed copies keep their settings in `%APPDATA%\deej`.

For the first start, daily use, troubleshooting and file locations, read the [user guide](docs/USER-GUIDE.md).

## Configuration

The settings window writes `config.yaml` for you. You do not need to edit it by hand. When you save, your comments in the file stay.

This is a short example:

```yaml
slider_mapping:
  0: master
  1: chrome.exe
  2: deej.games
  3:
    - spotify.exe
    - deej.music
  4: mic
  5: deej.unmapped

com_port: auto
slider_curve: linear
slider_deadzone: 2
```

Targets you can use:

| Target | Meaning |
| --- | --- |
| `master` | Master output volume |
| `mic` | Default microphone |
| `system` | System sounds |
| `deej.current` | The app that has focus |
| `deej.unmapped` | All apps that no other slider controls |
| `deej.games`, `deej.music`, `deej.voice`, `deej.browsers` | App categories |
| `chrome.exe` | One app, by its exe name |

The full list of keys is in the [user guide](docs/USER-GUIDE.md) and in the comments of `config.yaml`.

## Hardware

deej nuts uses the same board as the original project. The board is an Arduino (Micro, Leonardo, Pro Micro, Uno or Nano). It has slide potentiometers or knobs, one for each channel, wired to the analog pins.

![Schematic](assets/schematic.png)

For the parts list, the schematic, the build guide and the 3D print files, use the original project:

- [deej README, "Build your own!"](https://github.com/omriharel/deej)
- [Thingiverse collection](https://thingiverse.com/omriharel/collections/deej)

The sketch is in the `arduino/` folder of this repository. deej nuts can also put the program on the board for you (Board > Program a board). This was tested only with test boards so far.

The board sends one line many times each second over USB serial. Each line has one value for each slider, from 0 to 1023, for example:

```
512|1023|0|...
```

## Build from source

You need Go 1.22 or newer. On Windows, run this in the repository folder:

```
go build -ldflags "-H=windowsgui" -o deej.exe ./pkg/deej/cmd
```

- [docs/BUILDING.md](docs/BUILDING.md): Linux, macOS and the installer.
- [docs/HOW-IT-WORKS.md](docs/HOW-IT-WORKS.md): a tour of the code.
- [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md): how to help.

## License

MIT. See [LICENSE](LICENSE). deej nuts is a fork of [omriharel/deej](https://github.com/omriharel/deej).
