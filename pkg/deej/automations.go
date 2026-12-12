package deej

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// what a category slider does when a new app of its kind shows up
const (
	automationAuto = "auto" // add it right away
	automationAsk  = "ask"  // notify, and add it once the user says yes
	automationOff  = "off"  // only apps the user already added
)

// Automations holds the automation settings from config.yaml's "automations" block
type Automations struct {
	Modes          map[string]string `json:"modes"`          // category -> auto/ask/off
	NotifyNewApps  bool              `json:"notifyNewApps"`  // toast when an app joins a slider
	SuggestSimilar bool              `json:"suggestSimilar"` // offer "pair other music players too?"

	MatchNewApps  bool    `json:"matchNewApps"`  // set newly opened apps to their slider's position
	SmoothVolume  bool    `json:"smoothVolume"`  // ramp volume up gently when the board (re)connects
	RampSeconds   float64 `json:"rampSeconds"`   // how long the ramp takes, 0.5-10 s
	RampPickup    bool    `json:"rampPickup"`    // a louder slider waits for a wiggle (popup)
	VolumeOverlay bool    `json:"volumeOverlay"` // show an on-screen volume popup when a slider moves

	OverlayPosition  string `json:"overlayPosition"`  // e.g. bottom-center, top-right
	OverlayShow      string `json:"overlayShow"`      // "moved" (only the moved slider) or "all"
	OverlayDirection string `json:"overlayDirection"` // "horizontal" (stacked rows) or "vertical" (columns)
	OverlaySpacing   int    `json:"overlaySpacing"`   // extra gap between rows or columns, 0-24 px
	OverlayLook      string `json:"overlayLook"`      // "deej", "mac", "windows" or "linux"
	OverlayMonitor   string `json:"overlayMonitor"`   // device name of the screen for the popup ("" = the screen with the active window)

	// when Windows switches the default output (headset plugged in, etc.), set it to the slider's position
	FollowDeviceChange bool `json:"followDeviceChange"`
}

func defaultAutomations() Automations {
	a := Automations{
		Modes:          map[string]string{},
		NotifyNewApps:  false,
		SuggestSimilar: true,
		MatchNewApps:   true,
		SmoothVolume:   true,
		RampPickup:     true,
		RampSeconds:    defaultRampSeconds,
		VolumeOverlay:  true,

		OverlayPosition:  defaultOverlayPosition,
		OverlayShow:      overlayShowMoved,
		OverlayDirection: overlayDirectionHorizontal,
		OverlayLook:      overlayLookDeej,
	}
	for _, c := range allCategories {
		a.Modes[c.ID] = automationAuto
	}
	return a
}

func automationsFromMap(raw map[string]string) Automations {
	a := defaultAutomations()

	for _, c := range allCategories {
		switch strings.ToLower(strings.TrimSpace(raw[c.ID])) {
		case automationAsk:
			a.Modes[c.ID] = automationAsk
		case automationOff:
			a.Modes[c.ID] = automationOff
		}
	}

	if v, ok := raw["notify_new_apps"]; ok {
		a.NotifyNewApps, _ = strconv.ParseBool(v)
	}
	if v, ok := raw["suggest_similar_apps"]; ok {
		a.SuggestSimilar, _ = strconv.ParseBool(v)
	}
	if v, ok := raw["match_new_apps_to_slider"]; ok {
		a.MatchNewApps, _ = strconv.ParseBool(v)
	}
	if v, ok := raw["smooth_volume_on_connect"]; ok {
		a.SmoothVolume, _ = strconv.ParseBool(v)
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(raw["ramp_seconds"]), 64); err == nil {
		a.RampSeconds = clampRampSeconds(v)
	}
	if v, ok := raw["ramp_pickup"]; ok {
		a.RampPickup, _ = strconv.ParseBool(v)
	}
	if v, ok := raw["volume_overlay"]; ok {
		a.VolumeOverlay, _ = strconv.ParseBool(v)
	}
	if v, ok := raw["follow_default_device"]; ok {
		a.FollowDeviceChange, _ = strconv.ParseBool(v)
	}
	if v := strings.ToLower(strings.TrimSpace(raw["volume_overlay_position"])); overlayPositions[v] {
		a.OverlayPosition = v
	}
	a.OverlayShow = overlayShowOrDefault(raw["volume_overlay_show"])
	a.OverlayDirection = overlayDirectionOrDefault(raw["volume_overlay_direction"])
	if v, err := strconv.Atoi(strings.TrimSpace(raw["volume_overlay_spacing"])); err == nil {
		a.OverlaySpacing = clampOverlaySpacing(v)
	}
	a.OverlayMonitor = strings.TrimSpace(raw["volume_overlay_monitor"])
	a.OverlayLook = overlayLookOrDefault(raw["volume_overlay_look"])

	return a
}

const (
	overlayShowMoved           = "moved"
	overlayShowAll             = "all"
	overlayDirectionHorizontal = "horizontal"
	overlayDirectionVertical   = "vertical"
	maxOverlaySpacing          = 24

	// looks of the volume popup
	overlayLookDeej    = "deej"
	overlayLookMac     = "mac"
	overlayLookWindows = "windows"
	overlayLookLinux   = "linux"
)

// overlayLookOrDefault returns a known look name, else "deej"
func overlayLookOrDefault(v string) string {
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case overlayLookMac, overlayLookWindows, overlayLookLinux:
		return v
	}
	return overlayLookDeej
}

func overlayShowOrDefault(v string) string {
	if strings.ToLower(strings.TrimSpace(v)) == overlayShowAll {
		return overlayShowAll
	}
	return overlayShowMoved
}

func overlayDirectionOrDefault(v string) string {
	if strings.ToLower(strings.TrimSpace(v)) == overlayDirectionVertical {
		return overlayDirectionVertical
	}
	return overlayDirectionHorizontal
}

func clampOverlaySpacing(v int) int {
	if v < 0 {
		return 0
	}
	if v > maxOverlaySpacing {
		return maxOverlaySpacing
	}
	return v
}

func (a Automations) mode(category string) string {
	if m, ok := a.Modes[category]; ok {
		return m
	}
	return automationAuto
}

// PendingApp is a newly found app waiting for the user's ok (automation mode "ask")
type PendingApp struct {
	App      string `json:"app"`
	Category string `json:"category"`
	Slider   int    `json:"slider"`
}

// appChoices remembers the user's answers: apps added to their category slider, and apps that
// should never join one. it's kept in logs/app_choices.json next to deej's other internal files
type appChoices struct {
	lock     sync.Mutex
	path     string
	Approved map[string]string `json:"approved"` // app -> category
	Ignored  map[string]string `json:"ignored"`  // app -> category
}

func loadAppChoices() *appChoices {
	c := &appChoices{
		path:     filepath.Join(logDirectory, "app_choices.json"),
		Approved: map[string]string{},
		Ignored:  map[string]string{},
	}

	if raw, err := os.ReadFile(c.path); err == nil {
		json.Unmarshal(raw, c)
		if c.Approved == nil {
			c.Approved = map[string]string{}
		}
		if c.Ignored == nil {
			c.Ignored = map[string]string{}
		}
	}

	return c
}

// must be called with the lock held
func (c *appChoices) save() {
	os.MkdirAll(filepath.Dir(c.path), 0755)
	raw, _ := json.MarshalIndent(c, "", "  ")
	os.WriteFile(c.path, raw, 0644)
}

func (c *appChoices) isApproved(app string) bool {
	c.lock.Lock()
	defer c.lock.Unlock()
	_, ok := c.Approved[app]
	return ok
}

func (c *appChoices) isIgnored(app string) bool {
	c.lock.Lock()
	defer c.lock.Unlock()
	_, ok := c.Ignored[app]
	return ok
}

// decide applies the user's answer for an app: "add", "ignore", or "reset" to forget both
func (c *appChoices) decide(app, category, action string) {
	c.lock.Lock()
	defer c.lock.Unlock()

	delete(c.Approved, app)
	delete(c.Ignored, app)

	switch action {
	case "add":
		c.Approved[app] = category
	case "ignore":
		c.Ignored[app] = category
	}

	c.save()
}

func (c *appChoices) snapshot() (approved map[string]string, ignored map[string]string) {
	c.lock.Lock()
	defer c.lock.Unlock()
	approved, ignored = map[string]string{}, map[string]string{}
	for k, v := range c.Approved {
		approved[k] = v
	}
	for k, v := range c.Ignored {
		ignored[k] = v
	}
	return approved, ignored
}

// reload re-reads app_choices.json, e.g. after a backup was imported
func (c *appChoices) reload() {
	fresh := loadAppChoices()
	c.lock.Lock()
	c.Approved, c.Ignored = fresh.Approved, fresh.Ignored
	c.lock.Unlock()
}

const defaultRampSeconds = 2.0

// clampRampSeconds keeps the ramp time between half a second and ten seconds
func clampRampSeconds(v float64) float64 {
	if v != v || v <= 0 {
		return defaultRampSeconds
	}
	return math.Max(0.5, math.Min(10, v))
}
