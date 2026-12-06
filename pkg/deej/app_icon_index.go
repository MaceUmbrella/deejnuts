package deej

import (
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
