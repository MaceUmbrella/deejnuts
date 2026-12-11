package deej

import (
	"bytes"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"time"

	"github.com/omriharel/deej/pkg/deej/util"
)

const (
	crashlogFilename        = "deej-crash-%s.log"
	crashlogTimestampFormat = "2006.01.02-15.04.05"
	crashlogKeep            = 5 // newest crash logs to keep

	crashMessage = `-----------------------------------------------------------------
                        deej crashlog
-----------------------------------------------------------------
Unfortunately, deej has crashed. This really shouldn't happen!
If you have just seen this, please open an issue at
https://github.com/MaceUmbrella/deejnuts/issues and attach this log file.
-----------------------------------------------------------------
Time: %s
Panic occurred: %s
Stack trace:
%s
-----------------------------------------------------------------
`
)

// recoverFromPanic must run with defer at the top of a goroutine. it writes a crash log, tells the
// user and exits with code 1, so a broken state does not keep running
func (d *Deej) recoverFromPanic() {
	if r := recover(); r != nil {
		d.handlePanic(r)
	}
}

// crashDeej is the instance that recoverCrash reports to. it is set in NewDeej
var crashDeej *Deej

// recoverCrash is for goroutines of types that have no *Deej: defer it at the top. it calls
// recover itself, because recover only works when the deferred function calls it directly
func recoverCrash() {
	if r := recover(); r != nil {
		if crashDeej == nil {
			panic(r)
		}
		crashDeej.handlePanic(r)
	}
}

// handlePanic writes the crash log, tells the user and exits with code 1
func (d *Deej) handlePanic(r any) {
	// if we got here, we're recovering from a panic!
	now := time.Now()
	stack := debug.Stack()
	crashlogPath := filepath.Join(logDirectory, fmt.Sprintf(crashlogFilename, now.Format(crashlogTimestampFormat)))

	// a failure to write the log must not hide the crash: report it and still exit
	if err := util.EnsureDirExists(logDirectory); err != nil {
		d.logger.Errorw("Failed to create the crashlog directory", "error", err)
	} else {
		crashlogBytes := bytes.NewBufferString(fmt.Sprintf(crashMessage, now.Format(crashlogTimestampFormat), fmt.Sprint(r), stack))
		if err := ioutil.WriteFile(crashlogPath, crashlogBytes.Bytes(), os.ModePerm); err != nil {
			d.logger.Errorw("Failed to write the crashlog file", "error", err)
		} else {
			pruneCrashlogs(crashlogKeep)
		}
	}

	d.logger.Errorw("Encountered and logged panic, crashing",
		"crashlogPath", crashlogPath,
		"error", r,
		"stack", string(stack))
	d.logger.Sync()

	notifyAlways(d.notifier, "deej nuts stopped because of an error",
		fmt.Sprintf("For more information, look in %s", crashlogPath))

	// bye :( no signalStop here: the run loop that reads the stop channel can be the one that crashed
	removeInstanceFile()
	d.logger.Errorw("Quitting", "exitCode", 1)
	os.Exit(1)
}

// pruneCrashlogs deletes all but the newest keep crash logs. the names hold a sortable timestamp
func pruneCrashlogs(keep int) {
	matches, err := filepath.Glob(filepath.Join(logDirectory, fmt.Sprintf(crashlogFilename, "*")))
	if err != nil || len(matches) <= keep {
		return
	}

	sort.Strings(matches)
	for _, old := range matches[:len(matches)-keep] {
		os.Remove(old)
	}
}

