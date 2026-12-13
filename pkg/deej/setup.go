package deej

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// setupDoneMarker is a file in the logs folder. while it is missing, the settings window shows the setup guide
const setupDoneMarker = "setup-done"

// setupBackupDir gives the folder for the backup zip that setup makes. tests replace it
var setupBackupDir = downloadsDir

func setupMarkerPath() string {
	return filepath.Join(logDirectory, setupDoneMarker)
}

// setupDone reports whether the user finished or skipped the setup guide
func setupDone() bool {
	_, err := os.Stat(setupMarkerPath())
	return err == nil
}

// markSetupDone writes the marker, so the guide does not show again
func markSetupDone() error {
	if err := os.MkdirAll(logDirectory, 0755); err != nil {
		return err
	}
	return os.WriteFile(setupMarkerPath(), []byte("done"), 0644)
}

// applySetupMarkerAtStart: a config file from an earlier version means the user is not new,
// so the guide does not show. a first run (no config file yet) leaves the marker missing
func applySetupMarkerAtStart(configExisted bool) {
	if configExisted && !setupDone() {
		_ = markSetupDone()
	}
}

// UpstreamConfig holds the settings read from a config.yaml of the original deej
type UpstreamConfig struct {
	Path           string     `json:"path"`
	Sliders        [][]string `json:"sliders"`
	InvertSliders  bool       `json:"invertSliders"`
	COMPort        string     `json:"comPort"`
	BaudRate       int        `json:"baudRate"`
	NoiseReduction string     `json:"noiseReduction"`
}

var errNoUpstreamSliders = errors.New("This file has no sliders (slider_mapping).")

// readUpstreamConfig reads the YAML text of an original deej config. it never writes anything
func readUpstreamConfig(data []byte) (UpstreamConfig, error) {
	var raw struct {
		SliderMapping  map[interface{}]interface{} `yaml:"slider_mapping"`
		InvertSliders  bool                        `yaml:"invert_sliders"`
		COMPort        string                      `yaml:"com_port"`
		BaudRate       int                         `yaml:"baud_rate"`
		NoiseReduction string                      `yaml:"noise_reduction"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return UpstreamConfig{}, fmt.Errorf("This file is not a deej settings file: %w", err)
	}
	if len(raw.SliderMapping) == 0 {
		return UpstreamConfig{}, errNoUpstreamSliders
	}

	byIndex := map[int][]string{}
	max := -1
	for k, v := range raw.SliderMapping {
		idx, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(k)))
		if err != nil || idx < 0 || idx > 1000 {
			continue
		}
		var targets []string
		switch t := v.(type) {
		case string:
			targets = []string{t}
		case []interface{}:
			for _, item := range t {
				if str, ok := item.(string); ok {
					targets = append(targets, str)
				}
			}
		}
		byIndex[idx] = targets
		if idx > max {
			max = idx
		}
	}
	if max < 0 {
		return UpstreamConfig{}, errNoUpstreamSliders
	}

	sliders := make([][]string, max+1)
	for i := range sliders {
		sliders[i] = byIndex[i]
		if sliders[i] == nil {
			sliders[i] = []string{}
		}
	}

	return UpstreamConfig{
		Sliders:        sliders,
		InvertSliders:  raw.InvertSliders,
		COMPort:        raw.COMPort,
		BaudRate:       raw.BaudRate,
		NoiseReduction: raw.NoiseReduction,
	}, nil
}

// upstreamSearchFiles lists the places where an original deej config can be. empty folders are skipped
func upstreamSearchFiles() []string {
	var files []string
	add := func(dir string) {
		if dir != "" {
			files = append(files, filepath.Join(dir, "config.yaml"))
		}
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if base := os.Getenv(env); base != "" {
			add(filepath.Join(base, "deej"))
		}
	}
	if exe, err := executablePath(); err == nil {
		add(filepath.Dir(exe))
	}
	home, _ := os.UserHomeDir()
	folders := []string{downloadsDir()}
	if home != "" {
		folders = append(folders, filepath.Join(home, "Desktop"))
	}
	for _, folder := range folders {
		add(folder)
		add(filepath.Join(folder, "deej"))
	}
	return files
}

// findUpstreamConfigs looks for config files of the original deej. it only reads
func findUpstreamConfigs() []UpstreamConfig {
	return findUpstreamConfigsIn(upstreamSearchFiles())
}

func findUpstreamConfigsIn(files []string) []UpstreamConfig {
	own, _ := os.Stat(userConfigFilepath)
	seen := map[string]bool{}
	found := []UpstreamConfig{}
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil || info.IsDir() {
			continue
		}
		if own != nil && os.SameFile(own, info) {
			continue
		}
		abs, err := filepath.Abs(file)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		if info.Size() > 1<<20 {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		cfg, err := readUpstreamConfig(data)
		if err != nil {
			continue
		}
		cfg.Path = abs
		found = append(found, cfg)
	}
	return found
}

type setupInfo struct {
	Done     bool             `json:"done"`
	FirstRun bool             `json:"firstRun"`
	Fresh    EditableConfig   `json:"fresh"`
	Upstream []UpstreamConfig `json:"upstream"`
}

func (s *settingsServer) handleSetup(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodGet {
		return nil, fmt.Errorf("use GET")
	}
	return setupInfo{
		Done:     setupDone(),
		FirstRun: s.deej.firstRun,
		Fresh:    defaultEditableConfig(),
		Upstream: findUpstreamConfigs(),
	}, nil
}

func (s *settingsServer) handleSetupRead(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	return readUpstreamConfig(data)
}

type setupFinishRequest struct {
	Config    EditableConfig `json:"config"`
	Autostart bool           `json:"autostart"`
	Fresh     bool           `json:"fresh"`
}

func (s *settingsServer) handleSetupFinish(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	var req setupFinishRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if err := validateEditableConfig(&req.Config); err != nil {
		return nil, err
	}

	result := map[string]string{}
	if req.Fresh {
		backup, err := BackupConfig(setupBackupDir())
		if err != nil {
			return nil, fmt.Errorf("could not make a backup, so nothing changed: %w", err)
		}
		result["backup"] = backup
	}

	if err := s.applyConfig(req.Config, req.Autostart); err != nil {
		return nil, err
	}
	if err := markSetupDone(); err != nil {
		return nil, err
	}
	s.logger.Info("Finished the setup guide")
	return result, nil
}

func (s *settingsServer) handleSetupSkip(r *http.Request) (interface{}, error) {
	if r.Method != http.MethodPost {
		return nil, fmt.Errorf("use POST")
	}
	if err := markSetupDone(); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}
