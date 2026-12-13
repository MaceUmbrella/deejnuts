package deej

import (
	"fmt"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

const (
	rawLineCount     = 20
	diagLogLines     = 30
	diagLogTailBytes = 64 * 1024
)

// lineRing keeps the last raw lines from the board, for the diagnostics report
type lineRing struct {
	mu    sync.Mutex
	lines [rawLineCount]string
	next  int
	count int
}

func (r *lineRing) add(line string) {
	r.mu.Lock()
	r.lines[r.next] = line
	r.next = (r.next + 1) % rawLineCount
	if r.count < rawLineCount {
		r.count++
	}
	r.mu.Unlock()
}

// snapshot returns the stored lines, oldest first
func (r *lineRing) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, r.count)
	for i := 0; i < r.count; i++ {
		out = append(out, r.lines[(r.next-r.count+i+2*rawLineCount)%rawLineCount])
	}
	return out
}

// redactPrivate replaces the home folder with %USERPROFILE% and the user name with <user>
func redactPrivate(text, home, username string) string {
	if home = strings.TrimRight(home, `\/`); len(home) > 3 {
		for _, variant := range []string{home, strings.ReplaceAll(home, `\`, `/`), strings.ReplaceAll(home, `\`, `\`)} {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(variant)).ReplaceAllString(text, "%USERPROFILE%")
		}
	}
	if i := strings.LastIndex(username, `\`); i >= 0 {
		username = username[i+1:] // DOMAIN\name
	}
	if username = strings.TrimSpace(username); username != "" {
		pattern := regexp.QuoteMeta(username)
		if len(username) < 4 {
			// a short name only counts as a whole word, so other text is not changed
			pattern = `\b` + pattern + `\b`
		}
		text = regexp.MustCompile(`(?i)`+pattern).ReplaceAllString(text, "<user>")
	}
	return text
}

func currentUserName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return os.Getenv("USERNAME")
}

// GET /api/diagnostics
func (s *settingsServer) handleDiagnostics(r *http.Request) (interface{}, error) {
	text := s.deej.buildDiagnostics()
	home, _ := os.UserHomeDir()
	return map[string]string{"text": redactPrivate(text, home, currentUserName())}, nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (d *Deej) buildDiagnostics() string {
	var b strings.Builder
	line := func(format string, args ...interface{}) { fmt.Fprintf(&b, format+"\n", args...) }
	head := func(title string) { b.WriteString("\n== " + title + " ==\n") }

	line("deej nuts diagnostics")
	head("Version")
	line("Version: %s", d.version)
	line("Tag: %s", d.versionTag)
	line("OS: %s %s", runtime.GOOS, runtime.GOARCH)
	line("Go: %s", runtime.Version())
	if uninstallerPath() != "" {
		line("Install type: installed")
	} else {
		line("Install type: portable")
	}

	head("Serial")
	st := d.serial.Status()
	line("No board: %s", yesNo(d.config.NoBoard))
	line("Connected: %s", yesNo(st.Connected))
	line("Port: %s", st.Port)
	line("Baud rate: %d", d.config.ConnectionInfo.BaudRate)
	line("com_port setting: %s", d.config.ConnectionInfo.COMPort)
	line("Receiving data: %s", yesNo(st.Receiving))
	line("Slider count: %d", len(st.Values))
	line("Last %d raw lines from the board:", rawLineCount)
	for _, l := range d.serial.rawLines.snapshot() {
		line("  %s", l)
	}

	head("Ports")
	if ports, err := ListSerialPorts(); err != nil {
		line("Could not list ports: %v", err)
	} else if len(ports) == 0 {
		line("No ports found")
	} else {
		for _, p := range ports {
			line("%s  VID:%s PID:%s  %s", p.Name, p.VID, p.PID, p.Product)
		}
	}

	head("Board health")
	h := d.serial.Health()
	line("Lines per second: %.0f, good: %d, bad: %d, disconnects in the last hour: %d",
		h.LinesPerSecond, h.GoodLines, h.BadLines, h.DisconnectsHour)
	if len(h.Warnings) == 0 {
		line("Warnings: none")
	}
	for _, w := range h.Warnings {
		line("Warning: %s", w)
	}

	head("Audio")
	apps, devices := d.sessions.audioTargets()
	line("Sessions: %s", strings.Join(apps, ", "))
	line("Devices: %s", strings.Join(devices, ", "))
	if outputsSupported {
		if outs, cur, err := listOutputs(); err == nil {
			names := []string{}
			for _, o := range outs {
				mark := ""
				if o.ID == cur {
					mark = " (default)"
				}
				names = append(names, o.Name+mark)
			}
			line("Playback devices: %s", strings.Join(names, ", "))
		}
	}

	head("Features")
	line("Paused: %s", yesNo(d.Paused()))
	line("Testing mode: %s", yesNo(d.Testing()))
	if d.config.Hotkeys.KeyboardSliders && d.boardConnected() {
		line("Keyboard sliders: yes (off: board connected)")
	} else {
		line("Keyboard sliders: %s", yesNo(d.config.Hotkeys.KeyboardSliders))
	}
	line("Volume popup: %s", yesNo(d.config.Automations.VolumeOverlay))
	line("Follow device changes: %s", yesNo(d.config.Automations.FollowDeviceChange))
	line("Pause shortcut: %q, switch output shortcut: %q", d.config.Hotkeys.Pause, d.config.Hotkeys.SwitchOutput)
	line("Next mode shortcut: %q, previous mode shortcut: %q", d.config.Hotkeys.NextMode, d.config.Hotkeys.PreviousMode)
	failures := strings.Join(HotkeyFailures(), ", ")
	if failures == "" {
		failures = "none"
	}
	line("Hotkey failures: %s", failures)

	head("Slider mapping")
	type row struct {
		idx     int
		targets string
	}
	rows := []row{}
	d.config.SliderMapping.iterate(func(idx int, targets []string) {
		rows = append(rows, row{idx, strings.Join(targets, ", ")})
	})
	sort.Slice(rows, func(i, j int) bool { return rows[i].idx < rows[j].idx })
	for _, r := range rows {
		line("Slider %d (%s): %s", r.idx+1, d.config.SliderOptions[r.idx].Name, r.targets)
	}

	head("Log (last lines)")
	b.WriteString(tailLines(filepath.Join(logDirectory, logFilename), diagLogLines))
	return b.String()
}

// tailLines returns the last n lines of a file (reads only its end)
func tailLines(path string, n int) string {
	f, err := os.Open(path)
	if err != nil {
		return "(no log file: " + err.Error() + ")\n"
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "(log not readable)\n"
	}
	start := info.Size() - diagLogTailBytes
	if start < 0 {
		start = 0
	}
	buf := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && len(buf) > 0 {
		return "(log not readable)\n"
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(buf), "\r\n", "\n"), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n") + "\n"
}
