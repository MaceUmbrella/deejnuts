# deej nuts: user guide

> **Warning: early software, not much tested.** Claude Code (an AI coding tool) wrote almost all of this fork. A person tested it by hand on only one Windows PC with one board. Expect bugs. Use it at your own risk. Make a backup of your settings (General > Backup) before you update. Hearing protection is on by default, but set a low volume before you connect the board.

deej nuts is a fork of the open-source deej slider volume mixer. Each slider on your board controls the volume of one app, or of a group of apps. This guide is for version 2.3.0.

## Contents

1. [What you need](#what-you-need)
2. [Install](#install)
3. [First start](#first-start)
4. [Daily use](#daily-use)
5. [Settings Q&A](#settings-qa)
6. [Troubleshooting](#troubleshooting)
7. [Where files are](#where-files-are)
8. [Getting help](#getting-help)

## What you need

- Windows 10 or 11. WebView2 is part of Windows 10 and 11, so you do not install it.
- An Arduino board that runs the deej sketch. The sketch sends lines like `v0|v1|...|vN` over USB serial. Each value is one slider.
- Linux also works. The settings window opens in your web browser.
- macOS is experimental. Only the master and mic targets work there.

## Install

### Option A: the installer

1. Open the Releases page of https://github.com/MaceUmbrella/deejnuts.
2. Download `deej-setup-<version>.exe`.
3. Run the file.
4. If Windows SmartScreen shows a warning, click **More info**, then **Run anyway**. The installer is not code-signed.
5. Select the options that you want:
   - **Start deej with Windows**
   - **Desktop shortcut**
6. Finish the installer.

The installed copy keeps its settings in `%APPDATA%\deej`.

### Option B: the portable file

1. Download `deej.exe` from the Releases page.
2. Put it in a folder that you can write to.
3. Run it.

The portable copy keeps `config.yaml` next to the exe.

Do not run a portable copy and an installed copy at the same time. They both try to use the COM port. One of them will fail.

### Update

1. Open **General**.
2. Find the **Updates** card.
3. Click **Look now**.

An installed copy can update itself. Click **Update** when it shows. A portable copy shows a link. Download the new file yourself.

### Uninstall

1. Open the Windows Apps list.
2. Select deej nuts and click Uninstall.
3. Select **Also remove my settings and logs** if you want to delete your settings.

You can also use **General** > **Files** > **Uninstall…**. This button shows only in an installed copy.

## First start

Before you start, set a low volume on your PC. Connect the board to a USB port if you have one.

When you start deej nuts for the first time, the setup guide opens. It has three paths:

- **I am new to deej**: you have a board, or you will build one. The guide helps you connect the board and set your sliders.
- **I used deej before**: your board already runs deej. The guide can bring the sliders of the original deej.
- **No board**: you use deej nuts on a laptop or a PC without a board. See [Use deej nuts without a board](#use-deej-nuts-without-a-board).

Every step can be skipped. Nothing is saved until you select **Finish**.

To run the guide again, open **General** and click **Run setup again**. See [Settings Q&A](#settings-qa).

The **Save** bar shows when you have changes that are not saved. Click **Undo** to cancel them.

## Daily use

### The tray icon

deej nuts lives in the system tray. The icon is grey when no board is connected (but not in no board mode).

- **Left click** opens the quick popup.
- **Right click** opens the tray menu.

### The tray menu

- **Volume control** switches deej nuts on or off. When it is off, the sliders do not change the volume.
- **Volume popup** shows or hides the on-screen volume box.
- **Keyboard sliders** switches the keyboard sliders on or off.
- **Testing mode** reads the board but does not change the volume.
- **Mute the microphone** (or **Unmute the microphone**) mutes or unmutes the default microphone.
- **Sound output** shows the current playback device. Click it to select the next one. It shows only when Windows has two or more playback devices.
- **Settings** opens the settings window.
- **Find my board** looks for your board on all ports.
- **Quit** closes deej nuts.

### The quick popup

The quick popup shows your sliders. You can move them with the mouse.

- **Quick settings** has switches for **Volume popup**, **Smooth volume after reconnect**, **Volume memory**, **Testing mode** and **Start with Windows**.
- **New apps join their slider** shows the automation mode for each category. It shows only when a slider uses a category.
- The footer has a theme switch and the **Settings** button.

Click outside the popup to close it. The popup does not scroll.

### Pause hotkey

Push ctrl+shift+alt+p to pause or resume deej nuts. You can change this key in **Keyboard**.

### Volume popup

When you move a slider, a small box shows its name and level. It shows one row for each slider that moves. You can switch it off in **Popup and safety**. You can also change its size, opacity and time on screen there.

### Hearing protection

When the board connects, the volume can jump. Hearing protection stops this.

1. The volume ramps slowly to the slider position. The default ramp time is 2 seconds.
2. If a slider is higher than the current volume, deej nuts waits. A popup tells you which slider.
3. Move that slider up and down to confirm the louder volume.
4. If you do nothing for 60 seconds, deej nuts keeps the low volume.

### Use deej nuts without a board

You can use deej nuts on a laptop or a PC without a board. Choose **No board** in the setup guide, or turn on **I have no board** in **Board**. Then:

- deej nuts does not look for a board. The tray icon stays normal, and no "board not found" messages show.
- Use the keyboard sliders. Hold the modifier keys (default alt+shift) and push a slider key. For example, Alt+Shift+1 makes the first slider louder and Alt+Shift+Q makes it softer. Set **When deej starts** in **Keyboard** to choose the volume when deej nuts starts.
- Drag the sliders in the quick popup with the mouse.
- Use **Add slider** and **Remove slider** on the **Sliders** page. Without a board you can have up to 10 sliders.
- When you connect a board, a message tells you how to use it.

## Settings Q&A

Open the settings window from the tray menu or from the quick popup. Use the search box in the side menu to find a setting. Press Ctrl+F to search.

The header has a pause button. It stops all volume changes until you resume. The status dot shows if the board is connected. Click the connection status (for example **Looking for your board**) to open the **Board** page.

### Sliders

**Q: What does each slider control?**
Each slider card has a name box and a target. Select the target and pick apps. One slider can control many apps.

**Q: What are the special targets?**
- **Master volume**: your default speakers.
- **Microphone**: your default recording device.
- **System sounds**: Windows sounds (Windows only).
- **Current app**: the app in the active window.
- **Everything else**: all apps that are not on a slider.
- **All games**, **All music players**, **All voice chat apps**, **All browsers**: the slider follows every app of that kind, also new ones.
- **Mode selector**: the slider picks a mode (see Modes).
- **Microphone: name**: one microphone that you pick by name. Use it when you have more than one microphone.
- **OBS: input** and **Voicemeeter: Strip** or **Bus**: these targets come from **Other apps**. See [Other apps](#other-apps).

The picker can also find an app that does not run now. Click **Find an .exe file…** or type the name of the app and push Enter.

**Q: How do I name a slider?**
Type in the name box on the card. The default name is "Slider 1", "Slider 2" and so on. The name shows in the volume popup and on the cards.

**Q: What is the difference between Simple and Full?**
**Simple** and **Full** are two views of the slider cards. Use **Simple** for a short view. Use **Full** to see more detail.

**Q: What does Volume curve do?**
It changes how the slider position maps to volume. There are three choices:
- Linear: the volume follows the slider exactly.
- Log: more control at low volume, like a real audio knob.
- Exp: more control at high volume.

This setting applies to all sliders.

**Q: What is Dead zone?**
It sets the ends of the slider to exactly 0% and 100%. A worn slider then still gets to them. You can set 0 to 25 percent.

**Q: What does Invert all sliders do?**
It flips all sliders. Use it if your board is wired upside down.

### Modes

**Q: What is a mode?**
A mode is a named set of changes on top of your normal setup. **Default** is your normal slider setup. Other modes change it. For example, a Gaming mode can keep music and system sounds quiet. Make modes on the **Modes** page. Click **Add mode** and select a template, or start with a blank mode.

**Q: How do I switch modes?**
- Click a mode in the row of chips. The row is at the top of the tray menu and at the top of the quick popup. It shows only when you have at least one mode.
- Push the shortcut of the mode.
- Move the mode slider (see below).
- Let deej nuts switch for you (see Auto-switch below).
deej nuts shows "Mode: name" in the volume popup when the mode changes. Switching a mode does not change your saved settings.

**Q: What is a volume limit?**
A limit is the highest volume that an app can have in this mode. You can set a limit for one app, for a group (all games, all music players, all voice chat apps, all browsers), for **System sounds** or for **Master volume**. The slider can still move, but the volume stops at the limit. A limit also works for apps that are not on a slider. When the mode starts, deej nuts lowers such an app to the limit. When the mode ends, deej nuts puts the volume back, unless you changed it in the meantime. When a mode ends, a louder volume comes back slowly (see **Ramp time**). A quieter volume applies at once.

**Q: What is auto-switch?**
In a mode, add the apps that must switch it on. When one of these apps is in focus, the mode turns on. It stays on when you go to other apps. It ends when none of these apps run. Auto-switch works only on Windows.

**Q: What does the lock do?**
When you pick a mode yourself (chip, shortcut or mode slider), the mode is locked. A lock icon shows on its chip. Auto-switch does not change a locked mode. To unlock, click the locked chip, or select **Default**. Selecting **Default** also turns auto-switch on again.

**Q: What is the mode slider?**
Select **Mode selector** in the "What it controls" list of a slider. This slider does not change a volume. It picks the mode. The travel of the slider has one zone for each mode: **Default** is at the top of the slider (the high end), then your modes follow downwards in the order of the list. You can change the order with the arrow buttons. Move the slider to a new zone to switch to that mode. When the board connects again, the slider does not change the mode. Only one slider can be the mode selector.

**Q: Can a mode change the sound output or a slider?**
Yes. Select a **Sound output** (only on Windows) and Windows plays sound on that device while the mode is on. When the mode ends, deej nuts goes back to the device from before. Under **Slider changes**, you can select other apps for a slider, and another name, while the mode is on.

### Apps

**Q: What are the categories and automations?**
A slider can follow a category, for example all games. The **New apps** card has one row for each category. Each row has one of three modes:
- Auto: a new app of that category joins the slider at once.
- Ask: deej nuts asks you first.
- Off: nothing happens.

**Q: What does Tell me when an app joins a slider do?**
It shows a message when deej nuts adds an app to a slider.

**Q: What does Suggest similar apps do?**
It offers more apps of the same kind. For example, if Spotify is on a slider, deej nuts offers to add other music players.

**Q: What is Volume memory?**
An app that starts later gets the volume of its slider.

**Q: What does Look for new apps do?**
It sets how often deej nuts looks for apps that start to play audio. A longer time uses less power.

**Q: An app does not respond to its slider. What do I do?**
Click **Scan again** in the **Finding apps** card.

**Q: What is in Saved choices?**
It lists apps that you approved or ignored when deej nuts asked. You can reset a choice there.

### Popup and safety

**Q: How do I show or hide the volume popup?**
Use **Show the volume popup**. The popup shows on the monitor that has your mouse pointer.

**Q: How do I move the popup?**
Select a place in the **Position** picture. Click **Show a preview** to see it.

**Q: What are the size, opacity and time on screen of the popup?**
- **Size**: choose **Small**, **Normal** or **Large**.
- **Opacity**: a lower number lets you see more of the screen behind the popup. The range is 50 to 100 percent.
- **Time on screen**: how long the popup stays after you stop moving a slider. The range is 0.5 to 5 seconds. The default is 1.4 seconds.

**Q: Which screen shows the popup?**
Use **Show the popup on**. Pick a monitor, or let the popup follow the window that you use.

**Q: What does Smooth volume after reconnect do?**
When the board connects again, the volume changes slowly. It does not jump. If you switch it off, a warning shows: volume can change fast.

**Q: What is Ramp time?**
It is the number of seconds to reach the new volume. The range is 0.5 to 10 seconds.

**Q: What does Confirm louder volume with the slider do?**
After the board connects, a slider that is louder than the current volume waits. Move it up and down to confirm. A popup shows which slider. If you do nothing for 60 seconds, the volume stays low.

**Q: What does Follow device changes do?**
When you change speakers or connect a headset, deej nuts sets the new device to the level of the master slider. It is off by default.

### Board

**Q: How do I find my board?**
Click **Find my board**. deej nuts tests all ports and shows the result.

**Q: What are COM port and Speed (baud rate)?**
The **COM port** is the USB port of your board. Automatic is best. Click the refresh button to update the list. The **Speed (baud rate)** must match your sketch. Most sketches use 9600.

**Q: What does Connect again automatically do?**
When you unplug and plug the board, deej nuts connects again by itself.

**Q: What is Noise reduction?**
Increase it if the levels move when nobody touches the sliders. The choices are Low, Normal and High.

**Q: What is Board health?**
It shows how well the board works. It lists statistics, warnings and the state of each slider. Use it to find a noisy or stuck slider.

**Q: What is Testing mode?**
deej nuts reads the board and shows the values, but it does not change the volume. The mode stops when deej nuts starts again. Without a board, move the test sliders on the screen.

**Q: What do the Board lights choices do?**
- **Normal**: on Micro and Leonardo boards, the TX and RX lights flash only when you move a slider.
- **Off**: the lights on the board stay off.
- **Show modes**: the L light blinks one time for Default, two times for the first mode, and so on. It blinks slowly when deej is paused.
- **Flash with all data**: the TX and RX lights flash with every line, like the stock program.

First put the new board program on your board (**Program a board**). On Uno and Nano boards, the USB chip controls the TX and RX lights. The board program changes only the L light.

**Q: Can I put the program on a new board?**
Yes. The **Program a board** card writes a deej sketch to a board. Select the **Port**, the **Board** and the **Number of sliders**. Use the **Lights** choice to set the lights of the new program. The choices are **Flash when a slider moves**, **Always off**, **Show the mode (L light blinks)** and **Flash with all data**. Then click **Write the program**.

**Q: Can I go back to my old board program?**
Yes. Before **Program a board** writes anything, deej nuts saves a copy of the program on your board. The copies are in the folder **firmware-backups** (click **Open backup folder**). You can also click **Back up my board** at any time. To go back, click **Restore a backup** and select a copy. deej nuts keeps the newest 20 copies. If deej nuts cannot save a copy, it writes nothing. You can then select **Flash without a backup** and try again. With **Use my own .hex file** you can put your own program on the board.

**Warning:** only fake boards were tested. The tool erases the board. Make sure that you select the right port. Do not use it on a board that holds data that you want to keep.

### Keyboard

**Q: How do I change the pause shortcut?**
Click the box in **Pause or resume deej nuts**. Push the keys that you want. Click **Clear** to switch the shortcut off. These shortcuts work in all of Windows, also when the settings window is closed.

**Q: How do I switch the sound output with a shortcut?**
Click the box in **Switch sound output**. Push the keys that you want. Each push selects the next playback device in Windows, for example from speakers to headphones. A message shows the new device. The tray menu has the same function: click **Sound output** there. This feature works on Windows only.

**Q: How do I select the devices to switch between?**
In the **Sound output** card, select the devices in **Devices to switch between**. If you select no device, deej nuts uses all active playback devices.
**Q: How do I mute the microphone with a shortcut?**
Click the box in **Mute the microphone**, in the **Microphone** card. Push the keys that you want. Each push mutes or unmutes the default microphone. The tray menu has the same item.

**Q: How do I use push to talk?**
In the **Microphone** card, click the box in **Push to talk or push to mute**. Push the keys that you want. In **Mode of the push key**, select Talk or Mute. Talk: the microphone is muted until you hold the key. Mute: the microphone is on until you hold the key. When you clear the box or close deej nuts, the microphone goes back to its old state.

**Q: How do I add the app in front to a slider?**
In **Keyboard**, find the **Add the app in front** card. Click the box and push the keys that you want. Select the slider in **Slider that gets the app**. Then put an app in front and push the keys. The tray menu also has the row **Add the app in front to a slider**. A message tells you what deej nuts did.

**Q: How do I send an app to other speakers?**
In the **Sound output** card, find **Apps on other speakers**. Add an app and select its output. Remove the row to put the app back on the Windows output.

**Q: What are keyboard sliders?**
They are sliders that you move with the keyboard. Use them on a laptop or to try deej nuts without a board. Switch them on with **Use keyboard sliders**.

**Q: How do I use the keyboard sliders?**
Hold the modifier keys. Push a key in the column of a slider. The table in the page shows the keys.

**Q: What are Modifier keys?**
They are the keys that you hold with the slider keys. The choices are alt+shift, ctrl+alt+shift, ctrl+alt and ctrl+shift. Windows uses some combinations. The page shows a warning if a combination is not available.

**Q: How do the keys move a slider?**
Each key push moves the slider up or down a little. Set the size of a step in **Step size**. An old setting that used fixed levels (100, 75, 50 and 25 percent) now works as steps.

**Q: What does When deej starts do?**
It sets the keyboard sliders when deej nuts starts. The choices are **Use the current volume**, **Use the last positions** and **Set apps to 100%**. The master volume does not change.

**Q: Why does Windows refuse my hotkey?**
Another program or Windows already uses it. Select a different key combination.

### Other apps

The **Other apps** page has three cards: OBS Studio, Voicemeeter and Send slider values. Click **Save** to keep your changes.

**Q: How do I control an OBS input with a slider?**
1. In OBS, open **Tools** > **WebSocket Server Settings**. Turn on the WebSocket server. OBS 28 or newer is needed.
2. In deej nuts, open **Other apps**.
3. Switch on **Connect to OBS**. Enter the **Host**, **Port** and **Password** of the OBS WebSocket server. The default port is 4455.
4. Click **Save**. The status line under the settings shows if deej nuts is connected.
5. Open **Sliders**. Select a target for a slider. Under **OBS and Voicemeeter**, select **OBS: <input name>**.

The OBS inputs show in the picker only when deej nuts is connected to OBS.

**Q: How do I control a Voicemeeter strip or bus with a slider?**
1. Install Voicemeeter. Voicemeeter works on Windows only.
2. Open **Sliders**. Select a target for a slider. Under **OBS and Voicemeeter**, select **Voicemeeter: Strip 1** to **Strip 8**, or **Bus 1** to **Bus 8**.

The slider sets the gain. It goes from -60 dB at the bottom to 0 dB at three quarters of the way up, and to +12 dB at the top.

**Q: How do I send the value of a slider to another program?**
Use **Send slider values** in **Other apps**. Each output sends the value of one slider.
1. Click **Add**.
2. Select the **Slider** and the **Type**: HTTP, MQTT or OSC.
3. Fill in the fields for that type:
   - HTTP: **Web address**, **Method** (GET or POST) and, for POST, **Body**.
   - MQTT: **Broker (host:port)**, **Topic**, and optional **User name** and **Password**. Turn on **Retain the message** if you need it.
   - OSC: **Host (host:port)** and **OSC address**.
4. Click **Save**.

In an address or body, {value} is 0 to 100. {value01} is 0.000 to 1.000. deej nuts sends at most 10 times each second. The last value always arrives.

**Q: Where are the OBS and Voicemeeter settings stored?**
deej nuts stores the OBS and Voicemeeter settings in `config.yaml` as plain text. This includes the OBS password. MQTT passwords are plain text too. Use passwords that you use nowhere else.

A short example in `config.yaml`:

```yaml
obs: {enabled: true, host: "127.0.0.1", port: 4455, password: ""}
outputs:
  - {slider: 0, type: http, url: "http://localhost:8080/v/{value}", method: GET}
slider_mapping:
  1: obs:Game Audio
  2: vm:strip0
```

### Appearance

**Q: How do I change the theme?**
Open **Theme**. The choices are Match Windows, Light, Dark and Midnight. You see the change at once. Click **Save** to keep it.

**Q: How do I change the accent color?**
Select a color in **Accent color**.

**Q: What is Slider direction?**
**Vertical** looks like most deej boards. **Horizontal** is the other choice. It applies to the settings and to the quick popup.

**Q: What is Touch screen mode?**
It makes buttons, switches and sliders larger. They are easier to touch with a finger.

**Q: How do I change the size of the window items?**
Use the slider in **Size**. The range is 80 to 150 percent. Click **Reset** to go back to 100 percent.

**Q: What is the start screen?**
It is a small window that shows when deej nuts starts slowly. Use **Show a start screen when deej nuts opens slowly** to switch it on or off. Use **Wait before it shows** to set the delay, from 0 to 10 seconds.

### General

**Q: How do I make deej nuts start with Windows?**
Switch on **Start deej nuts with Windows**.

**Q: What is Start in the system tray?**
When Windows starts deej nuts, no window opens. You only see the tray icon.

**Q: Why does Start with Windows show as off?**
You can turn off deej nuts in **Task Manager** > **Startup apps**. Then the settings window shows **Start deej nuts with Windows** as off. Switch it on again to start deej nuts with Windows. deej nuts also repairs its start entry by itself when you move or reinstall it.

**Q: What does Show notifications do?**
It is a switch, and it is on by default. When it is off, deej nuts hides all pop-up messages in the Windows notification area. Crash messages always show.

**Q: What is the Help card?**
It has four buttons:
- **User guide**: opens this guide on GitHub in your browser.
- **Report a problem**: opens a new issue on GitHub. Attach the log files.
- **Open logs folder**: opens the folder with the log files.
- **Copy diagnostics**: copies a report about your setup (version, board, ports, audio, settings and the last log lines). deej nuts removes your user name and home folder from it. Paste the report in your problem report.

**Q: What happens when I close the settings window?**
If you have changes that are not saved, deej nuts asks you. Click **Save**, **Do not save** or **Cancel**. The first time you close the settings window, a message tells you that deej nuts is still on in the system tray. This message shows only when notifications are on.

**Q: How do I make a backup?**
Click **Back up** in the **Backup** card. deej nuts saves your settings as a .zip file in Downloads.

**Q: How do I restore a backup?**
Click **Select file…** and pick a deej backup .zip or a `config.yaml` file. deej nuts checks the file first. A file without a valid slider list, port or baud rate is not used, and your settings stay the same. If the file is good, deej nuts makes a backup of your current settings before it uses the file.

**Q: How do I import a config from the original deej?**
In the **Backup** card, click **Import a deej config**. Select the `config.yaml` file of the original deej. deej nuts takes the slider apps, invert, port, speed and noise settings. It keeps all other settings. It first makes a backup.

**Q: How do I run setup again?**
In the **General** card, click **Run setup again**. The guide starts. You can keep your settings or start fresh. If you start fresh, deej nuts makes a backup .zip in your Downloads folder first. Changes that you did not save are lost. This replaces **Reset all settings**.

**Q: How do updates work?**
Switch on **Look for updates every day** to check each day. Click **Look now** to check at once. Click **Update** when a new version shows.

**Q: What does Skip this version do?**
When a new version shows, you can click **Skip this version**. deej nuts then shows no message for that version. The page says **You skipped vX**, with an **Install anyway** button. A newer version shows again. Each new version shows its message one time only.

**Q: Where can I read what changed?**
Open **What is new**. It lists the changes of each version.

**Q: How do I open the settings folder?**
Click **Open** in **Settings folder**.

## Troubleshooting

**Q: deej nuts does not find my board. What do I do?**
1. Check the USB cable. Some cables only carry power.
2. Click **Find my board** in **Board**.
3. Close the Arduino Serial Monitor, the Arduino IDE and any other deej program. Only one program can use a COM port.
4. Check that no second copy of deej nuts runs. Use only the installed or the portable copy.
5. Check that the baud rate matches your sketch.

Since version 2.2.0, deej nuts looks for the board again when a port sends no data for 5 seconds.

**Q: deej stopped when the volume popup came on the screen.**
This problem was in version 2.2.0. Update to 2.2.1 or later. Open **General** and click **Look now** in the **Updates** card.

**Q: The port is busy. Why?**
Another program uses the port. See the steps above. Close it, then unplug and plug the board.

**Q: The volume jumps.**
- Switch on **Smooth volume after reconnect**.
- Increase **Noise reduction** in **Board**.
- Look at **Board health** for a bad slider.
- Increase **Dead zone** in **Sliders**.

**Q: An app is not on a slider.**
Click **Scan again** in **Apps**. The app must play audio before deej nuts can find it. If it still fails, add the app by name in the picker.

**Q: Windows refuses my hotkey.**
Select a different combination in **Keyboard**. Windows or another program uses the first one.

**Q: The window is white or blank.**
The WebView2 runtime is probably missing or broken. Install the Evergreen WebView2 Runtime from Microsoft. Then start deej nuts again.

**Q: deej does not start with Windows.**
1. Check **Startup** in **General**. Switch on **Start deej nuts with Windows**.
2. Open **Task Manager** > **Startup apps**. Make sure that deej nuts is on.

**Q: The tray icon is gone.**
Since version 1.5.0, the icon comes back by itself after Windows Explorer restarts.

**Q: The sliders do not work after the PC wakes up.**
Since version 1.5.0, deej nuts connects again by itself after sleep. Wait a few seconds.

**Q: Pop-up messages are gone.**
Check **Show notifications** in **General** > **Notifications**. Switch it on if it is off.

**Q: Where are the logs?**
In the settings folder, in the `logs` folder. Open `deej-latest-run.log` for the current run. Open `deej-previous-run.log` for the run before. Crash logs are named `deej-crash-*.log`. deej nuts keeps only the 5 newest crash logs.

## Where files are

Installed copy: `%APPDATA%\deej`. Portable copy: the folder of `deej.exe`. Click **Open** in **General** > **Files** to go there.

| File | Purpose |
| --- | --- |
| `config.yaml` | All your settings. |
| `logs\deej-latest-run.log` | Log of the current run. |
| `logs\deej-previous-run.log` | Log of the run before. |
| `logs\deej-crash-*.log` | Crash logs. Only the 5 newest are kept. |
| `app_choices.json` | Your saved app choices (approved and ignored apps). |
| `%LOCALAPPDATA%\deej\settings-webview` | Data of the settings window (WebView2 cache). |

You can edit `config.yaml` by hand, but use the settings window when you can.

## Getting help

Open an issue on https://github.com/MaceUmbrella/deejnuts. Include the version, your Windows version and `deej-latest-run.log`. Remove any private data from the log first. You can also click **Report a problem** in the **Help** card. It opens a new issue on GitHub.

deej nuts is a fork of deej by omriharel (https://github.com/omriharel/deej). Thanks to the upstream project and its contributors.
