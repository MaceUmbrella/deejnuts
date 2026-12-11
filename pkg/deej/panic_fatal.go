package deej

import (
	"fmt"
	"os"
	"path/filepath"

	"go.uber.org/zap"

	"github.com/omriharel/deej/pkg/deej/util"
)

// fatalLogName receives runtime fatal errors (access violations in Windows calls, concurrent map
// writes). They skip recover, so recoverFromPanic never sees them, and a windowsgui build has no
// visible stderr: before 1.6.0 such a crash left no log at all
const fatalLogName = "deej-fatal-current.log"

// setupFatalCrashLog keeps the fatal error of the last run as a normal crash log, then sends the
// fatal error output of this run to a fresh file (Windows only, see redirectStderr)
func setupFatalCrashLog(logger *zap.SugaredLogger) {
	if err := util.EnsureDirExists(logDirectory); err != nil {
		return
	}
	rotateFatalLog(logger)
	if err := redirectStderr(filepath.Join(logDirectory, fatalLogName)); err != nil {
		logger.Warnw("Could not set up the fatal error log", "error", err)
	}
}

// rotateFatalLog renames a non-empty fatal log of the last run to a normal crash log
func rotateFatalLog(logger *zap.SugaredLogger) {
	path := filepath.Join(logDirectory, fatalLogName)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		dest := filepath.Join(logDirectory, fmt.Sprintf(crashlogFilename, info.ModTime().Format(crashlogTimestampFormat)))
		if err := os.Rename(path, dest); err == nil {
			pruneCrashlogs(crashlogKeep)
			logger.Warnw("deej stopped with a fatal error in the last run", "crashlogPath", dest)
		}
	}
}
