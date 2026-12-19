# Building deej

deej is a single Go program. You need **Go 1.22 or later** and **git**. The settings window's
HTML, CSS and JavaScript are embedded into the binary, so there's nothing else to bundle.

## What you need

| Tool | Needed for | Get it |
| --- | --- | --- |
| Go 1.22 or later | every build | https://go.dev/dl/ |
| git | getting the source | https://git-scm.com/ |
| NSIS 3 | only the Windows installer | `winget install NSIS.NSIS` or https://nsis.sourceforge.io |
| GTK 3 + Ayatana AppIndicator dev packages | only Linux builds | `sudo apt-get install libgtk-3-dev libayatana-appindicator3-dev` |
| Xcode command line tools | only macOS builds | `xcode-select --install` |
| arduino-cli | only to rebuild the board firmware files | https://arduino.github.io/arduino-cli/ |

The repository has everything else: the source, the embedded settings UI, the icon resource file and the firmware files.

## Quick build (Windows)

```bat
git clone https://github.com/MaceUmbrella/deejnuts
cd deejnuts
go build -ldflags "-H=windowsgui -X main.versionTag=v1.4.5 -X main.buildType=release" -o deej.exe ./pkg/deej/cmd
```

Run `deej.exe`. It makes a `config.yaml` next to itself on the first start (portable mode).
Run the tests with `go test ./pkg/...`.

## Windows

Windows builds don't need cgo or a C compiler.

```bat
git clone https://github.com/MaceUmbrella/deejnuts
cd deejnuts
go build -ldflags "-H=windowsgui" -o deej.exe ./pkg/deej/cmd
```

The file details, icon and manifest come from `pkg/deej/cmd/rsrc_windows_amd64.syso`. To make it again (for
example for a new version), run `go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --in winres/winres.json
--out pkg/deej/cmd/rsrc --product-version 2.2.0.0 --file-version 2.2.0.0`. `installer/build-installer.sh` does this.
Do not strip the exe (`-s -w`): Windows Defender's ML is more likely to flag a stripped, unsigned Go exe.

`-H=windowsgui` hides the console window. Leave it out while debugging to see the log output.
`installer/build-installer.sh` does the same and embeds the version and commit.

The settings window uses the Microsoft Edge WebView2 runtime (built into Windows 10 and 11)
through [go-webview2](https://github.com/jchv/go-webview2), which is pure Go.

### Installer

The installer is built with [NSIS](https://nsis.sourceforge.io). On Windows, install NSIS and run
`makensis -DVERSION=1.4.0 installer\deej.nsi` after building `build\deej.exe`. From Linux or WSL:

```sh
sudo apt-get install nsis
./installer/build-installer.sh 1.4.0      # builds build/deej.exe and build/deej-setup-1.4.0.exe
```

You can also cross-compile the Windows build from Linux or macOS:
`GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o deej.exe ./pkg/deej/cmd`.

## Linux

Linux builds use cgo for the tray icon (GTK and Ayatana AppIndicator) and PulseAudio
(or PipeWire's PulseAudio server) for volume control.

```sh
# Debian / Ubuntu
sudo apt-get install build-essential libgtk-3-dev libayatana-appindicator3-dev
# Fedora
sudo dnf install gcc gtk3-devel libayatana-appindicator-gtk3-devel
# Arch
sudo pacman -S base-devel gtk3 libayatana-appindicator

go build -ldflags "-s -w" -o deej ./pkg/deej/cmd
```

On older distros that only have `libappindicator3-dev`, build with `-tags legacy_appindicator`.
The settings window opens in your default browser. Your user needs access to the serial port,
usually by joining the `dialout` (Debian/Ubuntu) or `uucp` (Arch) group.

## macOS (experimental)

```sh
xcode-select --install     # the C compiler, for the tray icon
go build -ldflags "-s -w" -o deej ./pkg/deej/cmd
```

macOS has no public per-app volume API, so on a Mac deej controls `master` (output volume)
and `mic` (input volume) through AppleScript. App names in `slider_mapping` are ignored. The board
shows up as `/dev/cu.usbmodem…` or `/dev/cu.usbserial…`, and `com_port: auto` finds it. The settings
window opens in your browser, and "start at login" adds a LaunchAgent.

## Tests

```sh
go test ./pkg/...
```

## Releases

Pushing a tag like `v1.4.0` runs `.github/workflows/release.yml`, which builds the Windows
installer, a portable zip and Linux and macOS binaries, writes `checksums.txt`, and publishes a
GitHub release. deej's update check reads that release, so the tag and the release's
`deej-setup-*.exe` and `checksums.txt` assets are all it needs.

Builds check for updates in the repository set at build time:
`-ldflags "-X github.com/omriharel/deej/pkg/deej.UpdateRepo=owner/name"`. The release workflow sets
it to the repository it runs in. A build with no version tag (a development build) never offers updates.
