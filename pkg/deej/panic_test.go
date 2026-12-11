package deej

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// the child process panics inside a goroutine guarded by recoverFromPanic. the parent checks
// that it exits with code 1, writes a crash log and keeps only the newest crashlogKeep logs
func TestRecoverFromPanicWritesCrashLog(t *testing.T) {
	if os.Getenv("DEEJ_PANIC_CHILD") == "1" {
		d := &Deej{logger: zap.NewNop().Sugar(), notifier: &fakeNotifier{}}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer d.recoverFromPanic()
			panic("test panic")
		}()
		<-done
		os.Exit(0) // not reached when the crash handler works
	}

	dir := t.TempDir()
	logs := filepath.Join(dir, logDirectory)
	if err := os.MkdirAll(logs, 0755); err != nil {
		t.Fatal(err)
	}
	// 6 old crash logs: after the crash only the newest 5 may stay
	for i := 0; i < 6; i++ {
		name := fmt.Sprintf(crashlogFilename, fmt.Sprintf("2000.01.0%d-00.00.00", i+1))
		if err := os.WriteFile(filepath.Join(logs, name), []byte("old"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestRecoverFromPanicWritesCrashLog$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "DEEJ_PANIC_CHILD=1")
	err := cmd.Run()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("child exit = %v, want exit code 1", err)
	}

	matches, _ := filepath.Glob(filepath.Join(logs, fmt.Sprintf(crashlogFilename, "*")))
	if len(matches) != crashlogKeep {
		t.Fatalf("crash logs kept = %d, want %d", len(matches), crashlogKeep)
	}
	newest := matches[len(matches)-1]
	raw, _ := os.ReadFile(newest)
	if !strings.Contains(string(raw), "test panic") || !strings.Contains(string(raw), "MaceUmbrella/deejnuts/issues") {
		t.Fatalf("newest crash log %s does not hold the panic and the issues link:\n%s", newest, raw)
	}
}
