package deej

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"
)

// index of installed exes (lower-case base name -> full path), built lazily in
// the background from App Paths, Start menu shortcuts, Uninstall keys and game libraries

const (
	exeIndexBudget  = 10 * time.Second
	exeIndexRefresh = 10 * time.Minute
	exeIndexWait    = 50 * time.Millisecond
)

type exeIndex struct {
	mu       sync.Mutex
	paths    map[string]string
	built    time.Time
	building bool
	done     chan struct{} // closed when the running build ends
}

var installedExes = &exeIndex{}

// findInstalledExe returns the path for an exe name. ready is false while the
// first build runs (the caller should not cache a miss then)
func findInstalledExe(name string) (string, bool) {
	return installedExes.find(name)
}

func (x *exeIndex) find(name string) (string, bool) {
	x.mu.Lock()
	if !x.building && (x.paths == nil || time.Since(x.built) > exeIndexRefresh) {
		x.building = true
		x.done = make(chan struct{})
		go x.build(x.done)
	}
	paths, done := x.paths, x.done
	x.mu.Unlock()

	if paths == nil {
		select {
		case <-done:
			x.mu.Lock()
			paths = x.paths
			x.mu.Unlock()
		case <-time.After(exeIndexWait):
			return "", false
		}
	}
	p := paths[name]
	if p == "" {
		p = fuzzyExeMatch(name, paths) // the running exe may be a renamed or generated relative of an installed one
	}
	if p != "" {
		if _, err := os.Stat(p); err != nil {
			p = ""
		}
	}
	return p, true
}

func (x *exeIndex) build(done chan struct{}) {
	paths := buildExeIndex(time.Now().Add(exeIndexBudget))
	x.mu.Lock()
	x.paths = paths
	x.built = time.Now()
	x.building = false
	x.mu.Unlock()
	close(done)
}

type indexBuilder struct {
	paths    map[string]string
	deadline time.Time
}

func (b *indexBuilder) expired() bool { return time.Now().After(b.deadline) }

// add keeps the first path seen for a name, so earlier sources win
func (b *indexBuilder) add(path string) {
	base := exeBaseLower(path)
	if base == "" {
		return
	}
	if _, ok := b.paths[base]; !ok {
		b.paths[base] = path
	}
}

func (b *indexBuilder) addIfExists(path string) {
	if path == "" {
		return
	}
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		b.add(path)
	}
}

// walk adds every .exe under root down to maxDepth folder levels
func (b *indexBuilder) walk(root string, maxDepth int) {
	rootDepth := strings.Count(filepath.Clean(root), string(os.PathSeparator))
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if b.expired() {
			return fs.SkipAll
		}
		if d.IsDir() {
			if strings.Count(filepath.Clean(p), string(os.PathSeparator))-rootDepth >= maxDepth ||
				(p != root && isJunkDir(d.Name())) {
				return fs.SkipDir
			}
			return nil
		}
		if isJunkExe(d.Name()) {
			return nil
		}
		b.add(p)
		return nil
	})
}

func buildExeIndex(deadline time.Time) map[string]string {
	b := &indexBuilder{paths: map[string]string{}, deadline: deadline}
	b.fromAppPaths()
	b.fromStartMenu()
	b.fromUninstall()
	b.fromGameLibraries()
	return b.paths
}

func (b *indexBuilder) fromAppPaths() {
	const sub = `Software\Microsoft\Windows\CurrentVersion\App Paths`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, sub, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			if b.expired() {
				return
			}
			sk, err := registry.OpenKey(root, sub+`\`+n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			v, _, err := sk.GetStringValue("")
			sk.Close()
			if err != nil {
				continue
			}
			v = strings.Trim(strings.TrimSpace(v), `"`)
			if exp, err := registry.ExpandString(v); err == nil {
				v = exp
			}
			if strings.HasSuffix(strings.ToLower(n), ".exe") {
				// the key name is the exe name the user types, the value is where it lives
				if _, ok := b.paths[strings.ToLower(n)]; !ok {
					if st, err := os.Stat(v); err == nil && !st.IsDir() {
						b.paths[strings.ToLower(n)] = v
					}
				}
			}
			b.addIfExists(v)
		}
	}
}

func (b *indexBuilder) fromStartMenu() {
	for _, env := range []string{"APPDATA", "ProgramData"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		root := filepath.Join(base, `Microsoft\Windows\Start Menu\Programs`)
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if b.expired() {
				return fs.SkipAll
			}
			if !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".lnk") {
				b.addIfExists(lnkTarget(p))
			}
			return nil
		})
	}
}

// lnkTarget reads the local target path out of a .lnk file (MS-SHLLINK LinkInfo block)
func lnkTarget(file string) string {
	data, err := os.ReadFile(file)
	if err != nil || len(data) < 0x4C || binary.LittleEndian.Uint32(data) != 0x4C {
		return ""
	}
	flags := binary.LittleEndian.Uint32(data[0x14:])
	pos := 0x4C
	if flags&0x1 != 0 { // HasLinkTargetIDList
		if pos+2 > len(data) {
			return ""
		}
		pos += 2 + int(binary.LittleEndian.Uint16(data[pos:]))
	}
	if flags&0x2 == 0 || pos+28 > len(data) { // HasLinkInfo
		return ""
	}
	li := data[pos:]
	size := int(binary.LittleEndian.Uint32(li))
	if size < 28 || size > len(li) {
		return ""
	}
	li = li[:size]
	hdr := int(binary.LittleEndian.Uint32(li[4:]))
	if binary.LittleEndian.Uint32(li[8:])&0x1 == 0 { // VolumeIDAndLocalBasePath
		return ""
	}
	ansi := func(off int) string {
		if off <= 0 || off >= len(li) {
			return ""
		}
		end := off
		for end < len(li) && li[end] != 0 {
			end++
		}
		return string(li[off:end])
	}
	wide := func(off int) string {
		if off <= 0 || off+2 > len(li) {
			return ""
		}
		var u []uint16
		for i := off; i+1 < len(li); i += 2 {
			c := binary.LittleEndian.Uint16(li[i:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return string(utf16Decode(u))
	}
	basePath := ansi(int(binary.LittleEndian.Uint32(li[16:])))
	suffix := ansi(int(binary.LittleEndian.Uint32(li[24:])))
	if hdr >= 0x24 && len(li) >= 0x24 {
		if s := wide(int(binary.LittleEndian.Uint32(li[28:]))); s != "" {
			basePath = s
		}
		if s := wide(int(binary.LittleEndian.Uint32(li[32:]))); s != "" {
			suffix = s
		}
	}
	if basePath == "" {
		return ""
	}
	return basePath + suffix
}

func utf16Decode(u []uint16) []rune {
	var out []rune
	for i := 0; i < len(u); i++ {
		c := rune(u[i])
		if c >= 0xD800 && c < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] < 0xE000 {
			c = (c-0xD800)<<10 + (rune(u[i+1]) - 0xDC00) + 0x10000
			i++
		}
		out = append(out, c)
	}
	return out
}

func (b *indexBuilder) fromUninstall() {
	const sub = `Software\Microsoft\Windows\CurrentVersion\Uninstall`
	type loc struct {
		root  registry.Key
		path  string
		flags uint32
	}
	for _, l := range []loc{
		{registry.LOCAL_MACHINE, sub, registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`, 0},
		{registry.CURRENT_USER, sub, 0},
	} {
		k, err := registry.OpenKey(l.root, l.path, registry.ENUMERATE_SUB_KEYS|l.flags)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			if b.expired() {
				return
			}
			sk, err := registry.OpenKey(l.root, l.path+`\`+n, registry.QUERY_VALUE|l.flags)
			if err != nil {
				continue
			}
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			dir, _, _ := sk.GetStringValue("InstallLocation")
			sk.Close()
			if icon = cleanDisplayIcon(icon); icon != "" {
				if exp, err := registry.ExpandString(icon); err == nil {
					icon = exp
				}
				b.addIfExists(icon)
			}
			if dir = strings.Trim(strings.TrimSpace(dir), `"`); dir != "" && filepath.IsAbs(dir) {
				b.walk(dir, 2)
			}
		}
	}
}

func (b *indexBuilder) fromGameLibraries() {
	var libs []string
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		steam, _, _ := k.GetStringValue("SteamPath")
		k.Close()
		if steam != "" {
			steam = filepath.FromSlash(steam)
			libs = append(libs, steam)
			if data, err := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf")); err == nil {
				libs = append(libs, parseLibraryFolders(string(data))...)
			}
		}
	}
	seen := map[string]bool{}
	for _, lib := range libs {
		key := strings.ToLower(filepath.Clean(lib))
		if seen[key] {
			continue
		}
		seen[key] = true
		// Unreal games keep the exe in <game>\<name>\Binaries\Win64, which is 5 levels down
		b.walk(filepath.Join(lib, "steamapps", "common"), 6)
	}
	b.fromEpicManifests()
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if pf := os.Getenv(env); pf != "" {
			b.walk(filepath.Join(pf, "Epic Games"), 6)
			b.walk(filepath.Join(pf, "GOG Galaxy", "Games"), 4)
		}
	}
	for _, p := range []string{`C:\GOG Games`, `C:\Games`} {
		b.walk(p, 4)
	}
	// Xbox / Game Pass: <drive>:\XboxGames\<game>\Content (WindowsApps itself is skipped: access denied)
	for _, drive := range []string{`C:\`, `D:\`, `E:\`} {
		games, err := os.ReadDir(filepath.Join(drive, "XboxGames"))
		if err != nil {
			continue
		}
		for _, g := range games {
			if g.IsDir() {
				b.walk(filepath.Join(drive, "XboxGames", g.Name(), "Content"), 5)
			}
		}
	}
	// per-user installs (Stremio, Discord, ...)
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		b.walk(filepath.Join(la, "Programs"), 3)
	}
}

// fromEpicManifests reads the Epic launcher's install manifests, so games on any drive are found
func (b *indexBuilder) fromEpicManifests() {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests", "*.item"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		dir, exe := parseEpicManifest(data)
		if dir == "" {
			continue
		}
		if exe != "" {
			b.addIfExists(filepath.Join(dir, exe))
		}
		b.walk(dir, 6)
	}
}
