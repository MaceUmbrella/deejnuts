package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/omriharel/deej/pkg/deej"
)

var (
	gitCommit  string
	versionTag string
	buildType  string

	verbose      bool
	openSettings bool
	autostarted  bool
)

func init() {
	flag.BoolVar(&verbose, "verbose", false, "show verbose logs (useful for debugging serial)")
	flag.BoolVar(&verbose, "v", false, "shorthand for --verbose")
	flag.BoolVar(&openSettings, "settings", false, "open the settings window on startup")
	flag.BoolVar(&autostarted, "autostart", false, "set when Windows starts deej: respects start_in_tray")
	flag.Parse()
}

func main() {

	// deej reads config.yaml from the working directory: its own folder, or AppData when installed
	if _, err := deej.PrepareWorkingDirectory(); err != nil {
		fmt.Fprintln(os.Stderr, "Failed to prepare deej's folder:", err)
	}

	// already running? have that deej open its settings window instead of starting a second one
	if deej.SignalRunningInstance() {
		return
	}

	// first we need a logger
	logger, err := deej.NewLogger(buildType)
	if err != nil {
		panic(fmt.Sprintf("Failed to create logger: %v", err))
	}

	named := logger.Named("main")
	named.Debug("Created logger")

	named.Infow("Version info",
		"gitCommit", gitCommit,
		"versionTag", versionTag,
		"buildType", buildType)

	// provide a fair warning if the user's running in verbose mode
	if verbose {
		named.Debug("Verbose flag provided, all log messages will be shown")
	}

	// create the deej instance
	d, err := deej.NewDeej(logger, verbose)
	if err != nil {
		named.Fatalw("Failed to create deej object", "error", err)
	}

	// if injected by build process, set version info to show up in the tray
	if buildType != "" && (versionTag != "" || gitCommit != "") {
		identifier := gitCommit
		if versionTag != "" {
			identifier = versionTag
		}

		versionString := fmt.Sprintf("Version %s-%s", buildType, identifier)
		d.SetVersion(versionString)
	}

	d.SetVersionTag(versionTag)

	d.SetAutostarted(autostarted)

	if openSettings {
		d.OpenSettingsOnStart()
	}

	// onwards, to glory
	if err = d.Initialize(); err != nil {
		named.Fatalw("Failed to initialize deej", "error", err)
	}
}
