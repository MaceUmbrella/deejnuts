package deej

import (
	"fmt"
	"sort"
	"strings"
)

// monitorInfo is one connected screen. ID is the device name, e.g. \\.\DISPLAY2
type monitorInfo struct {
	ID                       string
	Handle                   uintptr
	Left, Top, Right, Bottom int32
	Primary                  bool
}

// MonitorChoice is one screen in the settings window's list
type MonitorChoice struct {
	ID     string `json:"id"`
	Label  string `json:"label"`  // "Monitor 1"
	Detail string `json:"detail"` // "2560 × 1440, main"
}

// sortMonitors puts the screens in the order that they sit: left to right, then top to bottom
func sortMonitors(ms []monitorInfo) []monitorInfo {
	out := append([]monitorInfo(nil), ms...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Left != b.Left {
			return a.Left < b.Left
		}
		if a.Top != b.Top {
			return a.Top < b.Top
		}
		return a.ID < b.ID
	})
	return out
}

// monitorChoices numbers the screens 1..n in the order that they sit
func monitorChoices(ms []monitorInfo) []MonitorChoice {
	out := []MonitorChoice{}
	for i, m := range sortMonitors(ms) {
		detail := fmt.Sprintf("%d × %d", m.Right-m.Left, m.Bottom-m.Top)
		if m.Primary {
			detail += ", main"
		}
		out = append(out, MonitorChoice{ID: m.ID, Label: fmt.Sprintf("Monitor %d", i+1), Detail: detail})
	}
	return out
}

// findMonitor looks up a screen by its device name. an empty name, or a screen that is not
// connected, gives false: the popup then follows the active window
func findMonitor(id string, ms []monitorInfo) (monitorInfo, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return monitorInfo{}, false
	}
	for _, m := range ms {
		if strings.EqualFold(m.ID, id) {
			return m, true
		}
	}
	return monitorInfo{}, false
}
