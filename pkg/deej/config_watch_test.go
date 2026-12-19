package deej

import (
	"os"
	"testing"
	"time"

	"go.uber.org/zap"
)

// the watcher is deej's own (not viper.WatchConfig): it reloads on a config.yaml write, ignores
// other files in the folder and stops cleanly. Editable() may run during reloads (loadLock)
func TestConfigWatcherReloadsOnlyOnConfigWrite(t *testing.T) {
	old, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })

	if err := os.WriteFile(userConfigFilepath, []byte("com_port: COM7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cc, err := NewConfig(zap.NewNop().Sugar(), &fakeNotifier{})
	if err != nil {
		t.Fatal(err)
	}
	if err := cc.Load(); err != nil {
		t.Fatal(err)
	}
	changes := cc.SubscribeToChanges()

	done := make(chan struct{})
	go func() { cc.WatchConfigFileChanges(); close(done) }()
	time.Sleep(200 * time.Millisecond) // let the watcher start

	// another file in the same folder: no reload
	if err := os.WriteFile("other.yaml", []byte("x: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
		t.Fatal("reloaded after a write to another file")
	case <-time.After(3 * reloadDebounce):
	}

	// read the editable config from another goroutine while reloads happen
	stopReads := make(chan struct{})
	readsDone := make(chan struct{})
	go func() {
		defer close(readsDone)
		for {
			select {
			case <-stopReads:
				return
			default:
				cc.Editable()
			}
		}
	}()

	if err := os.WriteFile(userConfigFilepath, []byte("com_port: COM9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
	case <-time.After(5 * time.Second):
		t.Fatal("no reload after config.yaml changed")
	}
	close(stopReads)
	<-readsDone

	if got := cc.ConnectionInfo.COMPort; got != "COM9" {
		t.Fatalf("COMPort = %q after reload, want COM9", got)
	}

	cc.StopWatchingConfigFile()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not stop")
	}
}
