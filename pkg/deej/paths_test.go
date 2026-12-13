package deej

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeAt(t *testing.T, path, content string, mod time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMigrateLegacyConfig(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)

	t.Run("copies when AppData has no config", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		writeAt(t, filepath.Join(exeDir, "config.yaml"), "legacy", old)

		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dataDir, "config.yaml")); got != "legacy" {
			t.Fatalf("config = %q, want legacy", got)
		}
	})

	t.Run("replaces an older AppData config and keeps a backup", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		writeAt(t, filepath.Join(dataDir, "config.yaml"), "default", old)
		writeAt(t, filepath.Join(exeDir, "config.yaml"), "legacy", newer)

		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dataDir, "config.yaml")); got != "legacy" {
			t.Fatalf("config = %q, want legacy", got)
		}
		if got := readFile(t, filepath.Join(dataDir, "config.yaml.before-migration")); got != "default" {
			t.Fatalf("backup = %q, want default", got)
		}
	})

	t.Run("keeps a newer AppData config", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		writeAt(t, filepath.Join(exeDir, "config.yaml"), "legacy", old)
		writeAt(t, filepath.Join(dataDir, "config.yaml"), "mine", newer)

		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dataDir, "config.yaml")); got != "mine" {
			t.Fatalf("config = %q, want mine", got)
		}
	})

	t.Run("only runs once", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		writeAt(t, filepath.Join(exeDir, "config.yaml"), "legacy", old)
		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}

		// the user changes the AppData config, then the legacy file gets touched again
		writeAt(t, filepath.Join(dataDir, "config.yaml"), "edited", newer)
		writeAt(t, filepath.Join(exeDir, "config.yaml"), "legacy again", time.Now())
		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dataDir, "config.yaml")); got != "edited" {
			t.Fatalf("config = %q, want edited", got)
		}
	})

	t.Run("no legacy config does nothing", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dataDir, "config.yaml")); !os.IsNotExist(err) {
			t.Fatalf("expected no config, got err=%v", err)
		}
	})
}

func TestMigrateLegacyFreshFlag(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)

	t.Run("new folder sets the flag", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		writeAt(t, filepath.Join(exeDir, userConfigFilepath), "legacy", old)

		legacyMigratedFresh = false
		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if !legacyMigratedFresh {
			t.Fatal("legacyMigratedFresh = false, want true")
		}
	})

	t.Run("replacing an older config does not set the flag", func(t *testing.T) {
		exeDir, dataDir := t.TempDir(), t.TempDir()
		writeAt(t, filepath.Join(dataDir, userConfigFilepath), "default", old)
		writeAt(t, filepath.Join(exeDir, userConfigFilepath), "legacy", newer)

		legacyMigratedFresh = false
		if err := migrateLegacyConfig(exeDir, dataDir); err != nil {
			t.Fatal(err)
		}
		if legacyMigratedFresh {
			t.Fatal("legacyMigratedFresh = true, want false")
		}
	})
}
