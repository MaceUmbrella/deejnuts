package deej

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// files that make up a backup: the config, and remembered add/ignore answers
var backupFiles = []string{userConfigFilepath, filepath.Join(logDirectory, "app_choices.json")}

// downloadsDir is the user's Downloads folder (falls back to the home folder)
func downloadsDir() string {
	if dir := platformDownloadsDir(); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	if d := filepath.Join(home, "Downloads"); dirExists(d) {
		return d
	}
	return home
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// BackupConfig writes deej-backup-<date>.zip with the config into dir (Downloads by default)
func BackupConfig(dir string) (string, error) {
	if dir == "" {
		dir = downloadsDir()
	}

	// never overwrite an earlier backup (e.g. the one being restored)
	stamp := time.Now().Format("2006-01-02-1504")
	path := filepath.Join(dir, fmt.Sprintf("deej-backup-%s.zip", stamp))
	for n := 2; ; n++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("deej-backup-%s-%d.zip", stamp, n))
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range backupFiles {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		w, err := zw.Create(filepath.ToSlash(file))
		if err != nil {
			return "", err
		}
		w.Write(raw)
	}
	if err := zw.Close(); err != nil {
		return "", err
	}

	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		return "", fmt.Errorf("write backup: %w", err)
	}
	return path, nil
}

// ImportConfig restores a backup .zip, or a plain config.yaml. the current config is backed up
// to Downloads first, so an import can always be undone
func ImportConfig(data []byte) (string, error) {
	files := map[string][]byte{}

	if bytes.HasPrefix(data, []byte("PK")) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", fmt.Errorf("that file isn't a valid backup zip")
		}
		for _, f := range zr.File {
			name := filepath.FromSlash(f.Name)
			for _, allowed := range backupFiles {
				if strings.EqualFold(name, allowed) && f.UncompressedSize64 < 1<<20 {
					rc, err := f.Open()
					if err != nil {
						continue
					}
					raw, _ := io.ReadAll(io.LimitReader(rc, 1<<20))
					rc.Close()
					files[allowed] = raw
				}
			}
		}
	} else {
		files[userConfigFilepath] = data
	}

	config, ok := files[userConfigFilepath]
	if !ok {
		return "", fmt.Errorf("the backup doesn't contain a config.yaml")
	}
	var probe map[string]interface{}
	if err := yaml.Unmarshal(config, &probe); err != nil || probe == nil {
		return "", fmt.Errorf("the config in that file isn't valid YAML")
	}
	if err := validateImportedConfig(probe); err != nil {
		return "", err
	}

	safety, err := BackupConfig("")
	if err != nil {
		return "", fmt.Errorf("couldn't back up the current config first: %w", err)
	}

	for name, raw := range files {
		os.MkdirAll(filepath.Dir(name), 0755)
		if err := os.WriteFile(name, raw, 0644); err != nil {
			return "", fmt.Errorf("write %s: %w", name, err)
		}
	}

	return safety, nil
}

// validateImportedConfig checks a config before it replaces the current one
func validateImportedConfig(probe map[string]interface{}) error {
	noSliders := fmt.Errorf("That file has no valid slider list.")

	mapping := map[interface{}]interface{}{}
	switch m := probe[configKeySliderMapping].(type) {
	case map[string]interface{}:
		for k, v := range m {
			mapping[k] = v
		}
	case map[interface{}]interface{}:
		mapping = m
	default:
		return noSliders
	}
	if len(mapping) == 0 {
		return noSliders
	}
	for key, value := range mapping {
		idx := -1
		switch k := key.(type) {
		case int:
			idx = k
		case string:
			n, err := strconv.Atoi(strings.TrimSpace(k))
			if err != nil {
				return noSliders
			}
			idx = n
		}
		if idx < 0 || idx > 63 {
			return noSliders
		}
		switch v := value.(type) {
		case string:
		case []interface{}:
			for _, item := range v {
				if _, ok := item.(string); !ok {
					return noSliders
				}
			}
		default:
			return noSliders
		}
	}

	if v, ok := probe[configKeyCOMPort]; ok {
		if port, isString := v.(string); !isString || strings.TrimSpace(port) == "" {
			return fmt.Errorf("That file has no valid port name. Use auto or a name like COM3.")
		}
	}
	if v, ok := probe[configKeyBaudRate]; ok {
		rate, isInt := v.(int)
		if !isInt || !validBaudRate(rate) {
			return fmt.Errorf("That file has no valid baud rate. Use a standard speed, for example 9600.")
		}
	}
	return nil
}
