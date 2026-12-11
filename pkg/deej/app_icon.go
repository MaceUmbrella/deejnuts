package deej

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	ps "github.com/mitchellh/go-ps"
)

// app icons for the settings window (slider cards show icons, not exe names).
// an icon is read from the exe of a running process with that name (or an installed exe from the index in
// app_icon_index_windows.go), then kept in
// <config folder>/icons/<name>.png, so it still shows after the app closes

const appIconSize = 48

var safeIconName = regexp.MustCompile(`^[\w .()+&-]{1,120}$`)

type appIconCache struct {
	mu     sync.Mutex
	missed map[string]time.Time // names with no icon, retried after a while
}

var appIcons = &appIconCache{missed: map[string]time.Time{}}

func appIconDir() string {
	return filepath.Join(configDir(), "icons")
}

// get returns the PNG for an exe name like "spotify.exe"
func (c *appIconCache) get(name string) ([]byte, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.HasSuffix(name, ".exe") || !safeIconName.MatchString(name) {
		return nil, false
	}
	file := filepath.Join(appIconDir(), name+".png")
	if data, err := os.ReadFile(file); err == nil && len(data) > 0 {
		return data, true
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.missed[name]; ok && time.Since(t) < 20*time.Second {
		return nil, false
	}

	path := runningExePath(name)
	if path == "" {
		var ready bool
		path, ready = findInstalledExe(name)
		if !ready {
			return nil, false // index still building: no cached miss, the next request retries
		}
	}
	if path == "" {
		c.missed[name] = time.Now()
		return nil, false
	}
	data, ok := exeIconPNG(path, appIconSize)
	if !ok {
		// e.g. Unreal "-Shipping" exes often have no icon: try the launcher exe next to them
		for _, alt := range iconFallbackExes(path) {
			if data, ok = exeIconPNG(alt, appIconSize); ok {
				break
			}
		}
	}
	if !ok {
		c.missed[name] = time.Now()
		return nil, false
	}
	delete(c.missed, name)
	if err := os.MkdirAll(appIconDir(), 0o755); err == nil {
		_ = os.WriteFile(file, data, 0o644)
	}
	return data, true
}

// runningExePath finds the full path of a running process with this exe name
func runningExePath(name string) string {
	procs, err := ps.Processes()
	if err != nil {
		return ""
	}
	for _, p := range procs {
		if strings.EqualFold(p.Executable(), name) {
			if path := processPathByPID(uint32(p.Pid())); path != "" {
				return path
			}
		}
	}
	return ""
}

// GET /api/app-icon?name=spotify.exe -> image/png, or 404 if there's no icon
func (s *settingsServer) handleAppIcon(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Deej-Token") != s.token && r.URL.Query().Get("token") != s.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	data, ok := appIcons.get(r.URL.Query().Get("name"))
	if !ok {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(data)
}
