package deej

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func inTempDir(t *testing.T) string {
	t.Helper()
	old, _ := os.Getwd()
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	return dir
}

func TestReadUpstreamConfig(t *testing.T) {
	cfg, err := readUpstreamConfig([]byte("slider_mapping:\n  0: master\n  1:\n    - chrome.exe\n    - oldname\ncom_port: COM4\ninvert_sliders: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sliders) != 2 || len(cfg.Sliders[0]) != 1 || cfg.Sliders[0][0] != "master" ||
		len(cfg.Sliders[1]) != 2 || cfg.Sliders[1][0] != "chrome.exe" || cfg.Sliders[1][1] != "oldname" {
		t.Fatalf("sliders: %v", cfg.Sliders)
	}
	if cfg.COMPort != "COM4" || !cfg.InvertSliders {
		t.Fatalf("got %+v", cfg)
	}
	if _, err := readUpstreamConfig([]byte("com_port: COM4\n")); err == nil {
		t.Fatal("no slider_mapping must be an error")
	}
	if _, err := readUpstreamConfig([]byte("{{{")); err == nil {
		t.Fatal("bad YAML must be an error")
	}
}

func TestFindUpstreamConfigsSkipsOwnAndBad(t *testing.T) {
	dir := inTempDir(t)
	os.WriteFile(userConfigFilepath, []byte("slider_mapping:\n  0: master\n"), 0644)
	other := filepath.Join(dir, "other.yaml")
	os.WriteFile(other, []byte("slider_mapping:\n  0: spotify.exe\n"), 0644)
	bad := filepath.Join(dir, "bad.yaml")
	os.WriteFile(bad, []byte("x: 1\n"), 0644)

	found := findUpstreamConfigsIn([]string{userConfigFilepath, other, bad, filepath.Join(dir, "none.yaml")})
	if len(found) != 1 || found[0].Sliders[0][0] != "spotify.exe" {
		t.Fatalf("found %+v", found)
	}
	findUpstreamConfigs() // must not panic or write
}

func TestSetupMarkerFirstRunVsUpgrade(t *testing.T) {
	inTempDir(t)
	applySetupMarkerAtStart(false)
	if setupDone() {
		t.Fatal("first run must leave the marker missing")
	}
	applySetupMarkerAtStart(true)
	if !setupDone() {
		t.Fatal("upgrade must set the marker")
	}
}

func setupTestServer(t *testing.T) *settingsServer {
	t.Helper()
	d := &Deej{config: &CanonicalConfig{}}
	return &settingsServer{deej: d, logger: zap.NewNop().Sugar(), token: "t"}
}

func TestSetupSkipVsCloseLeavesConfig(t *testing.T) {
	inTempDir(t)
	orig := []byte("slider_mapping:\n  0: master\n")
	os.WriteFile(userConfigFilepath, orig, 0644)
	// close: nothing runs
	if setupDone() {
		t.Fatal("marker must not exist")
	}
	s := setupTestServer(t)
	if _, err := s.handleSetupSkip(httptest.NewRequest(http.MethodPost, "/api/setup/skip", nil)); err != nil {
		t.Fatal(err)
	}
	if !setupDone() {
		t.Fatal("skip must write the marker")
	}
	if got, _ := os.ReadFile(userConfigFilepath); !bytes.Equal(got, orig) {
		t.Fatal("skip changed the config file")
	}
}

func TestSetupFinishFreshMakesBackup(t *testing.T) {
	inTempDir(t)
	os.WriteFile(userConfigFilepath, []byte("slider_mapping:\n  0: master\ncom_port: COM9\n"), 0644)
	backups := t.TempDir()
	old := setupBackupDir
	setupBackupDir = func() string { return backups }
	t.Cleanup(func() { setupBackupDir = old })

	s := setupTestServer(t)
	ec := defaultEditableConfig()
	ec.Sliders = [][]string{{"chrome.exe"}, {"master"}}
	ec.COMPort = "COM4"
	autostart, _ := AutostartEnabled()
	body, _ := jsonBody(setupFinishRequest{Config: ec, Autostart: autostart, Fresh: true})
	res, err := s.handleSetupFinish(httptest.NewRequest(http.MethodPost, "/api/setup/finish", body))
	if err != nil {
		t.Fatal(err)
	}
	path := res.(map[string]string)["backup"]
	if path == "" || filepath.Dir(path) != backups {
		t.Fatalf("backup path %q", path)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	zr.Close()
	if !setupDone() {
		t.Fatal("finish must write the marker")
	}
	raw, _ := os.ReadFile(userConfigFilepath)
	if !strings.Contains(string(raw), "COM4") || !strings.Contains(string(raw), "chrome.exe") || strings.Contains(string(raw), "COM9") {
		t.Fatalf("saved config wrong:\n%s", raw)
	}
}

func TestAPIMethodsHasSetup(t *testing.T) {
	if m := apiMethods["/api/setup"]; len(m) != 1 || m[0] != http.MethodGet {
		t.Fatalf("/api/setup: %v", m)
	}
	for _, p := range []string{"/api/setup/read", "/api/setup/finish", "/api/setup/skip"} {
		if m := apiMethods[p]; len(m) != 1 || m[0] != http.MethodPost {
			t.Fatalf("%s: %v", p, m)
		}
	}
}

func jsonBody(v interface{}) (*bytes.Reader, error) {
	raw, err := json.Marshal(v)
	return bytes.NewReader(raw), err
}
