package deej

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// helpers for the installed-exe index (see app_icon_index_windows.go).
// they hold no OS calls, so they build and test on every platform

var vdfPathLine = regexp.MustCompile(`^\s*"path"\s+"((?:[^"\\]|\\.)*)"`)

// parseLibraryFolders reads the "path" entries of Steam's libraryfolders.vdf
func parseLibraryFolders(vdf string) []string {
	var out []string
	for _, line := range strings.Split(vdf, "\n") {
		m := vdfPathLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		p := strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(m[1])
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// cleanDisplayIcon turns a DisplayIcon value like `"C:\A\b.exe",0` into `C:\A\b.exe`
func cleanDisplayIcon(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if v[0] == '"' {
		if end := strings.Index(v[1:], `"`); end >= 0 {
			v = v[1 : 1+end]
		} else {
			v = v[1:]
		}
	} else if i := strings.LastIndex(v, ","); i >= 0 {
		if _, ok := atoiOK(v[i+1:]); ok {
			v = v[:i]
		}
	}
	return strings.TrimSpace(v)
}

func atoiOK(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	n := 0
	for i, c := range s {
		if c == '-' && i == 0 && len(s) > 1 {
			continue
		}
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// exeBaseLower returns the lower-case base name of an .exe path, or "" for other files
func exeBaseLower(path string) string {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(path, `\`, "/")))
	if !strings.HasSuffix(base, ".exe") {
		return ""
	}
	return base
}

// isJunkExe tells if an exe is an installer, crash handler or runtime helper
// that never shows the app's own icon
func isJunkExe(base string) bool {
	base = strings.ToLower(base)
	if strings.HasPrefix(base, "unins") || strings.HasPrefix(base, "vcredist") || strings.HasPrefix(base, "vc_redist") {
		return true
	}
	for _, s := range []string{"setup", "crashhandler", "crashreport", "crashpad", "dxsetup", "dotnet", "webhelper", "installer", "uninstall", "redist", "updater", "runtime"} {
		if strings.Contains(base, s) {
			return true
		}
	}
	return false
}

// isJunkDir tells if a game sub-folder is not worth scanning for exes
func isJunkDir(name string) bool {
	switch strings.ToLower(name) {
	case "_commonredist", "redist", "redistributables", "directx", "vcredist", "__installer", "engine",
		"content", "paks", "movies", "localization", "saved", "logs", "mono", "monobleedingedge",
		"streamingassets", "plugins", "thirdparty", "node_modules", ".git":
		return true
	}
	return strings.HasSuffix(strings.ToLower(name), "_data")
}

// parseEpicManifest reads the install folder and launch exe out of an Epic *.item manifest
func parseEpicManifest(data []byte) (installDir, launchExe string) {
	var m struct {
		InstallLocation  string `json:"InstallLocation"`
		LaunchExecutable string `json:"LaunchExecutable"`
	}
	if json.Unmarshal(data, &m) != nil || m.InstallLocation == "" {
		return "", ""
	}
	return filepath.FromSlash(m.InstallLocation), filepath.FromSlash(m.LaunchExecutable)
}

// fuzzyExeMatch finds a close relative of a name that has no exe of its own, e.g.
// wardogs.exe -> wardogsclient-win64-shipping.exe, t6mp.exe -> t6zm.exe. names must be lower case
func fuzzyExeMatch(name string, paths map[string]string) string {
	stem := strings.TrimSuffix(name, ".exe")
	best := ""
	for cand, p := range paths {
		cs := strings.TrimSuffix(cand, ".exe")
		if isJunkExe(cand) || cs == stem || !inFuzzyRoot(p) {
			continue
		}
		ok := len(stem) >= 5 && strings.HasPrefix(cs, stem)
		if !ok && len(stem) >= 4 && len(cs) == len(stem) { // sibling: same length, only the last 2 characters differ
			ok = cs[:len(cs)-2] == stem[:len(stem)-2]
		}
		if ok && (best == "" || len(cand) < len(filepath.Base(best)) || (len(cand) == len(filepath.Base(best)) && p < best)) {
			best = p
		}
	}
	return best
}

// inFuzzyRoot reports whether a path is in a game library or a per-user programs folder. only
// there a similar exe name almost always means the same product (elsewhere it can be unrelated)
func inFuzzyRoot(p string) bool {
	// both separators: index paths are Windows paths, also when tests run on other systems
	l := strings.ToLower(strings.ReplaceAll(filepath.ToSlash(p), `\`, "/"))
	for _, root := range []string{"/steamapps/common/", "/epic games/", "/xboxgames/", "/gog galaxy/games/", "/gog games/", "/appdata/local/programs/"} {
		if strings.Contains(l, root) {
			return true
		}
	}
	return false
}

// iconFallbackExes lists other exes near a game exe (its folder and up to 5 parents,
// only inside a game library) to try when the exe itself has no icon
func iconFallbackExes(path string) []string {
	var out []string
	dir := filepath.Dir(path)
	for i := 0; i < 6; i++ {
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() && exeBaseLower(e.Name()) != "" && !isJunkExe(e.Name()) && !strings.EqualFold(filepath.Join(dir, e.Name()), path) {
					out = append(out, filepath.Join(dir, e.Name()))
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil // not inside a game library: other exes there are unrelated (e.g. System32)
		}
		switch strings.ToLower(filepath.Base(parent)) {
		case "common", "epic games", "xboxgames", "games":
			return out
		}
		dir = parent
	}
	return nil
}
