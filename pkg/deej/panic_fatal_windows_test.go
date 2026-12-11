package deej

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"go.uber.org/zap"
)

var fatalSink int

// TestFatalErrorIsLogged runs itself as a child process that crashes with an access violation
// (like the 1.6.0 GetId crash) and checks that the fatal error lands in the log file
func TestFatalErrorIsLogged(t *testing.T) {
	if os.Getenv("DEEJ_FATAL_CHILD") == "1" {
		setupFatalCrashLog(zap.NewNop().Sugar())
		fatalSink = *(*int)(unsafe.Add(unsafe.Pointer(nil), 0xf89423c0)) // crash on purpose
		return
	}

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestFatalErrorIsLogged$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "DEEJ_FATAL_CHILD=1")
	_ = cmd.Run()

	raw, err := os.ReadFile(filepath.Join(dir, logDirectory, fatalLogName))
	if err != nil {
		t.Fatalf("no fatal log: %v", err)
	}
	if !strings.Contains(string(raw), "fault") {
		t.Fatalf("fatal log has no fault message:\n%s", raw)
	}

	// next start: the old fatal log becomes a normal crash log
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	rotateFatalLog(zap.NewNop().Sugar())
	matches, _ := filepath.Glob(filepath.Join(logDirectory, "deej-crash-*.log"))
	if len(matches) != 1 {
		t.Fatalf("want 1 crash log after restart, got %v", matches)
	}
}
