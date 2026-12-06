# deej

> **Warning: early software, not much tested.** Claude Code (an AI coding tool) wrote almost all of this fork. A person tested it by hand on only one Windows PC with one board. Expect bugs. Use it at your own risk. Make a backup of your settings (General > Backup) before you update.
>
> **Start here:** [User guide (install, use, settings Q&A)](docs/USER-GUIDE.md) · [Download the latest release](../../releases/latest) · [Build it yourself](docs/BUILDING.md)

> **This is a community fork of [omriharel/deej](https://github.com/omriharel/deej)** with a settings app, an installer, automations and more. See [what this fork adds](#settings-window-this-fork). All credit for deej itself goes to its original author and contributors.

deej is an **open-source hardware volume mixer** for Windows and Linux PCs. It lets you use real-life sliders (like a DJ!) to **seamlessly control the volumes of different apps** (such as your music player, the game you're playing and your voice chat session) without having to stop what you're doing.

**Join the [deej Discord server](https://discord.gg/nf88NJu) if you need help or have any questions!**

[![Discord](https://img.shields.io/discord/702940502038937667?logo=discord)](https://discord.gg/nf88NJu)

> **_New:_** [work-in-progress deej FAQ](./docs/faq/faq.md)!

deej consists of a [lightweight desktop client](#features) written in Go, and an Arduino-based hardware setup that's simple and cheap to build. [**Check out some versions built by members of our community!**](./community.md)

**[Download the latest release](../../releases/latest) | [Video demonstration](https://youtu.be/VoByJ4USMr8) | [Build video by Tech Always](https://youtu.be/x2yXbFiiAeI)**

![deej](assets/build-3d-annotated.png)

> _**Psst!** [No 3D printer? No problem!](./assets/build-shoebox.jpg)_ You can build deej on some cardboard, a shoebox or even a breadboard :)

## Table of contents

- [Features](#features)
- [How it works](#how-it-works)
  - [Hardware](#hardware)
    - [Schematic](#schematic)
  - [Software](#software)
- [Settings window (this fork)](#settings-window-this-fork)
  - [User guide](docs/USER-GUIDE.md)
- [Slider mapping (configuration)](#slider-mapping-configuration)
- [Build your own!](#build-your-own)
  - [FAQ](#faq)
  - [Build video](#build-video)
  - [Bill of Materials](#bill-of-materials)
  - [Thingiverse collection](#thingiverse-collection)
  - [Build procedure](#build-procedure)
- [How to run](#how-to-run)
  - [Requirements](#requirements)
  - [Download and installation](#download-and-installation)
  - [Building from source](#building-from-source)
- [Community](#community)
- [License](#license)

## Features

deej is written in Go and [distributed](https://github.com/omriharel/deej/releases/latest) as a portable (no installer needed) executable.

- Bind apps to different sliders
  - Bind multiple apps per slider (i.e. one slider for all your games)
  - Bind the master channel
  - Bind "system sounds" (on Windows)
  - Bind specific audio devices by name (on Windows)
  - Bind currently active app (on Windows)
  - Bind all other unassigned apps
- Control your microphone's input level
- Lightweight desktop client, consuming around 10MB of memory
- Runs from your system tray
- Helpful notifications to let you know if something isn't working

> **Looking for the older Python version?** It's no longer maintained, but you can always find it in the [`legacy-python` branch](https://github.com/omriharel/deej/tree/legacy-python).

## How it works

### Hardware

- The sliders are connected to 5 (or as many as you like) analog pins on an Arduino Nano/Uno board. They're powered from the board's 5V output (see schematic)
- The board connects via a USB cable to the PC

#### Schematic

![Hardware schematic](assets/schematic.png)

### Software

- The code running on the Arduino board is a [C program](./arduino/deej-5-sliders-vanilla/deej-5-sliders-vanilla.ino) constantly writing current slider values over its serial interface
- The PC runs a lightweight [Go client](./pkg/deej/cmd/main.go) in the background. This client reads the serial stream and adjusts app volumes according to the given configuration file

## Settings window (this fork)

For install steps and answers about each setting, read the [user guide](docs/USER-GUIDE.md).

This fork adds a full settings app, an installer and a set of automations on top of deej. Nothing changes on the Arduino side: it reads the same serial stream, and your existing `config.yaml` keeps working. See [How it works](./docs/HOW-IT-WORKS.md) for a tour of the code, and [Building](./docs/BUILDING.md) to build it on Windows, macOS or Linux.

![Settings window](./docs/assets/settings.png)

Open it from the tray icon (right-click, **Settings**), or run `deej.exe --settings`. A left click on the tray icon opens a small **quick settings** popup with an on/off switch, live slider levels and the most used toggles.

| Page | What's there |
| --- | --- |
| **Sliders** | One card per slider with its live level and the icons of its apps. Name a slider at the top of its card (the name shows in the volume popup), and pick what it controls (apps you choose, or a category like *All games*). The curve (linear, log, exp), dead zone and invert are at the bottom and apply to all sliders. |
| **Automations** | Per category (games, music, voice chat, browsers): add new apps *Automatically*, *Ask me* first, or *Off*. Notifications, "pair similar apps" suggestions, volume memory, smooth volume on reconnect, and following default device changes (optional). |
| **Volume popup** | Turn the on-screen popup on or off, and click one of 9 spots on a little screen to choose where it shows. |
| **Board** | COM port (or *Automatic*), **Find my board**, baud rate, noise reduction. **Board health** shows updates per second, garbled lines, disconnects, and jitter per slider, with plain-language warnings. **Testing mode** reads the board without changing any volume, and on-screen sliders let you try deej with no board at all. |
| **Keyboard** | A global pause hotkey (default Ctrl+Shift+Alt+P) and **keyboard sliders**: hold Ctrl+Shift and press 1/Q/A/Z for slider 1 at 100/75/50/25%, 2/W/S/X for slider 2, and so on. Handy on a laptop or before your board is built. |
| **Appearance** | Match Windows, light, dark or midnight theme, an accent color, and an interface size. The window also scales with its own size. |
| **General** | Start with Windows, how often to look for new apps, **backup and restore** (backups go to your Downloads folder as a `.zip`), **updates** from this repository's GitHub releases, and a clean **uninstall**. |

Saving writes `config.yaml` and keeps its comments, and deej applies changes right away. On Windows the window uses the Microsoft Edge WebView2 runtime that comes with Windows 10 and 11. Elsewhere, or without WebView2, it opens in your browser.

### Installer and updates

The installer puts deej in `C:\Program Files\deej`, adds Start Menu shortcuts and an Apps & features entry, and can start deej with Windows. An installed deej keeps `config.yaml` and its logs in `%APPDATA%\deej`. The uninstaller removes deej, its shortcuts, its startup entry and its browser cache, and has a checkbox to also remove your settings for a completely clean uninstall.

deej checks this repository's latest GitHub release once a day (you can turn this off). When a newer version is out, **General > Updates** offers a one-click update: it downloads the installer, checks it against the release's `checksums.txt`, installs it silently and restarts deej. A portable `deej.exe` links you to the release page instead.

### New config keys

All optional. The settings window writes them for you.

```yaml
com_port: auto                 # find the board automatically
auto_reconnect: true
session_refresh_interval: 10   # seconds between scans for new apps (0 = only when needed)

slider_mapping:
  0: deej.games                # every game
  1:
    - deej.music               # every music player...
    - spotify.exe              # ...plus anything listed by name
  2: master

slider_curve: linear           # linear, log (finer at low volume) or exp
slider_deadzone: 2             # percent snapped to 0% and 100% at each end
slider_options:                # names shown in the volume popup
  0: {name: Games}
  1: {name: Music}

automations:
  games: ask                   # auto, ask or off, per category (games, music, voice, browsers)
  notify_new_apps: true
  suggest_similar_apps: true
  match_new_apps_to_slider: true
  smooth_volume_on_connect: true
  volume_overlay: true
  volume_overlay_position: bottom-center   # top-left ... bottom-right, or center
  follow_default_device: false

appearance: {theme: system, accent: "#3b6cf6", scale: 100}
hotkeys: {pause: ctrl+shift+alt+p, keyboard_sliders: false}
updates: {check: true}
```

## Slider mapping (configuration)

deej uses a simple YAML-formatted configuration file named [`config.yaml`](./config.yaml), placed alongside the deej executable.

The config file determines which applications (and devices) are mapped to which sliders, and which parameters to use for the connection to the Arduino board, as well as other user preferences.

**This file auto-reloads when its contents are changed, so you can change application mappings on-the-fly without restarting deej.**

It looks like this:

```yaml
slider_mapping:
  0: master
  1: chrome.exe
  2: spotify.exe
  3:
    - pathofexile_x64.exe
    - rocketleague.exe
  4: discord.exe

# set this to true if you want the controls inverted (i.e. top is 0%, bottom is 100%)
invert_sliders: false

# settings for connecting to the arduino board
com_port: COM4
baud_rate: 9600

# adjust the amount of signal noise reduction depending on your hardware quality
# supported values are "low" (excellent hardware), "default" (regular hardware) or "high" (bad, noisy hardware)
noise_reduction: default
```

- `master` is a special option to control the master volume of the system _(uses the default playback device)_
- `mic` is a special option to control your microphone's input level _(uses the default recording device)_
- `deej.unmapped` is a special option to control all apps that aren't bound to any slider ("everything else")
- On Windows, `deej.current` is a special option to control whichever app is currently in focus
- On Windows, you can specify a device's full name, i.e. `Speakers (Realtek High Definition Audio)`, to bind that device's level to a slider. This doesn't conflict with the default `master` and `mic` options, and works for both input and output devices.
  - Be sure to use the full device name, as seen in the menu that comes up when left-clicking the speaker icon in the tray menu
- `system` is a special option on Windows to control the "System sounds" volume in the Windows mixer
- All names are case-**in**sensitive, meaning both `chrome.exe` and `CHROME.exe` will work
- You can create groups of process names (using a list) to either:
    - control more than one app with a single slider
    - choose whichever process in the group that's currently running (i.e. to have one slider control any game you're playing)

## Build your own!

Building deej is very simple. You only need a few relatively cheap parts - it's an excellent starter project (and my first Arduino project, personally). Remember that if you need any help or have a question that's not answered here, you can always [join the deej Discord server](https://discord.gg/nf88NJu).

Build deej for yourself, or as an awesome gift for your gaming buddies!

### FAQ

I've started a highly focused effort of writing a proper FAQ page for deej, covering many basic and advanced topics.

It is still _very much a work-in-progress_, but I'm happy to [share it in its current state](./docs/faq/faq.md) in hopes that it at least covers some questions you might have.

FAQ feedback in our [community Discord](https://discord.gg/nf88NJu) is strongly encouraged :)

### Build video

In case you prefer watching to reading, Charles from the [**Tech Always**](https://www.youtube.com/c/TechAlways) YouTube channel has made [**a fantastic video**](https://youtu.be/x2yXbFiiAeI) that covers the basics of building deej for yourself, including parts, costs, assembly and software. I highly recommend checking it out!

### Bill of Materials

- An Arduino Nano, Pro Micro or Uno board
  - I officially recommend using a Nano or a Pro Micro for their smaller form-factor, friendlier USB connectors and more analog pins. Plus they're cheaper
  - You can also use any other development board that has a Serial over USB interface
- A few slider potentiometers, up to your number of free analog pins (the cheaper ones cost around 1-2 USD each, and come with a standard 10K Ohm variable resistor. These _should_ work just fine for this project)
  - **Important:** make sure to get **linear** sliders, not logarithmic ones! Check the product description
  - You can also use circular knobs if you like
- Some wires
- Any kind of box to hold everything together. **You don't need a 3D printer for this project!** It works fantastically with just a piece of cardboard or a shoebox. That being said, if you do have one, read on...

### Thingiverse collection

With many different 3D-printed designs being added to our [community showcase](./community.md), it felt right to gather all of them in a Thingiverse collection for you to browse. If you have access to a 3D printer, feel free to use one of the designs in your build.

**[Visit our community-created design collection on Thingiverse!](https://thingiverse.com/omriharel/collections/deej)**

> You can also [submit your own](https://discord.gg/nf88NJu) design to be added to the collection. Regardless, if you do upload your design to Thingiverse, _please add a `deej` tag to it so that others can find it more easily_.


### Build procedure

- Connect everything according to the [schematic](#schematic)
- Test with a multimeter to be sure your sliders are hooked up correctly
- Flash the Arduino chip with the sketch in [`arduino\deej-5-sliders-vanilla`](./arduino/deej-5-sliders-vanilla/deej-5-sliders-vanilla.ino)
  - _Important:_ If you have more or less than 5 sliders, you must edit the sketch to match what you have
- After flashing, check the serial monitor. You should see a constant stream of values separated by a pipe (`|`) character, e.g. `0|240|1023|0|483`
  - When you move a slider, its corresponding value should move between 0 and 1023
- Congratulations, you're now ready to run the deej executable!

## How to run

### Requirements

#### Windows

- Windows. That's it

#### Linux

- Install `libgtk-3-dev` and `libayatana-appindicator3-dev` for system tray support, then [build from source](./docs/BUILDING.md).

#### macOS (experimental)

- macOS has no per-app volume API, so deej controls `master` and `mic` only. Build from source, see [Building](./docs/BUILDING.md).

### Download and installation

- Download `deej-setup-<version>.exe` from the [latest release](../../releases/latest) and run it. deej starts in your system tray and opens its settings on the first run
- Prefer a portable copy? Download `deej-<version>-portable.zip` instead, unzip it anywhere and run `deej.exe`. It keeps `config.yaml` next to itself

### Building from source

If you'd rather not download a compiled executable, or want to extend deej or modify it to your needs, clone the repository and build it yourself with Go 1.22 or later. [Building](./docs/BUILDING.md) has the steps for Windows, macOS and Linux, and for the installer.

Like other Go packages, you can also use the `go get` tool: `go get -u github.com/omriharel/deej`. Please note that the package code now resides in the `pkg/deej` directory, and needs to be imported from there if used inside another project.

If you need any help with this, please [join our Discord server](https://discord.gg/nf88NJu).

## Community

[![Discord](https://img.shields.io/discord/702940502038937667?logo=discord)](https://discord.gg/nf88NJu)

deej is a relatively new project, but a vibrant and awesome community is rapidly growing around it. Come hang out with us in the [deej Discord server](https://discord.gg/nf88NJu), or check out a whole bunch of cool and creative builds made by our members in the [community showcase](./community.md).

The server is also a great place to ask questions, suggest features or report bugs (but of course, feel free to use GitHub if you prefer).

### Donations

If you love deej and want to show your support for this project, you can do so using the link below. Please don't feel obligated to donate - building the project and telling your friends about it goes a very long way! Thank you very much.

[![ko-fi](https://www.ko-fi.com/img/githubbutton_sm.svg)](https://ko-fi.com/omriharel)

### Contributing

Please see [`docs/CONTRIBUTING.md`](./docs/CONTRIBUTING.md).

## License

deej is released under the [MIT license](./LICENSE).
