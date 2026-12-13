package deej

import (
	"regexp"
	"strconv"
	"strings"
)

// Appearance holds how the settings window, quick settings and volume popup look
type Appearance struct {
	Theme  string `json:"theme"`  // system, light, dark or midnight
	Accent string `json:"accent"` // #rrggbb, or "system" for the accent color of Windows

	// AccentResolved is the color that Accent means now (#rrggbb). it is sent to the settings pages, never saved
	AccentResolved string `json:"accentResolved,omitempty"`
	Scale          int    `json:"scale"` // percent, 80-150

	// SliderLayout draws volume sliders "vertical" (like most boards) or "horizontal"
	SliderLayout string `json:"sliderLayout"`

	// Touch makes controls easier to hit with a finger (larger invisible hit areas)
	Touch bool `json:"touch"`

	// Splash shows a small start screen when deej takes longer than SplashDelay to start
	Splash bool `json:"splash"`

	// SplashDelay is how many seconds deej waits before it shows the start screen (0-10)
	SplashDelay int `json:"splashDelay"`
}

const (
	sliderLayoutVertical   = "vertical"
	sliderLayoutHorizontal = "horizontal"
)

const configKeyAppearance = "appearance"

const (
	defaultSplashDelay = 2
	accentSystem       = "system" // the accent color follows Windows
	fallbackAccent     = "#3b6cf6"
)

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func defaultAppearance() Appearance {
	return Appearance{Theme: "system", Accent: accentSystem, Scale: 100, SliderLayout: sliderLayoutVertical, Splash: true, SplashDelay: defaultSplashDelay}
}

func appearanceFromMap(raw map[string]string) Appearance {
	a := defaultAppearance()

	switch t := strings.ToLower(strings.TrimSpace(raw["theme"])); t {
	case "light", "dark", "midnight", "system":
		a.Theme = t
	}

	if c := strings.ToLower(strings.TrimSpace(raw["accent"])); c == accentSystem || hexColorPattern.MatchString(c) {
		a.Accent = c
	}

	if v, err := strconv.Atoi(strings.TrimSpace(raw["scale"])); err == nil {
		a.Scale = clampInt(v, 80, 150)
	}

	switch l := strings.ToLower(strings.TrimSpace(raw["slider_layout"])); l {
	case sliderLayoutVertical, sliderLayoutHorizontal:
		a.SliderLayout = l
	}

	if v, err := strconv.ParseBool(strings.TrimSpace(raw["touch"])); err == nil {
		a.Touch = v
	}

	if v, err := strconv.ParseBool(strings.TrimSpace(raw["splash"])); err == nil {
		a.Splash = v
	}

	if v, err := strconv.Atoi(strings.TrimSpace(raw["splash_delay"])); err == nil {
		a.SplashDelay = clampInt(v, 0, 10)
	}

	return a
}

func (a Appearance) normalized() Appearance {
	n := appearanceFromMap(map[string]string{
		"theme": a.Theme, "accent": a.Accent, "scale": strconv.Itoa(a.Scale),
		"slider_layout": a.SliderLayout, "touch": strconv.FormatBool(a.Touch),
		"splash": strconv.FormatBool(a.Splash), "splash_delay": strconv.Itoa(a.SplashDelay),
	})
	if a.Scale == 0 {
		n.Scale = 100
	}
	return n
}

// accentHex is the accent as #rrggbb: the color of Windows for "system"
func (a Appearance) accentHex() string {
	if a.Accent == accentSystem {
		return systemAccentHex()
	}
	if !hexColorPattern.MatchString(a.Accent) {
		return fallbackAccent
	}
	return a.Accent
}

// accentRGB returns the accent color's components
func (a Appearance) accentRGB() (byte, byte, byte) {
	c := a.accentHex()
	v, _ := strconv.ParseUint(c[1:], 16, 32)
	return byte(v >> 16), byte(v >> 8), byte(v)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// where the volume popup appears on screen
var overlayPositions = map[string]bool{
	"top-left": true, "top-center": true, "top-right": true,
	"middle-left": true, "center": true, "middle-right": true,
	"bottom-left": true, "bottom-center": true, "bottom-right": true,
	"auto": true,
}

// "auto" is the natural place of the popup look
const defaultOverlayPosition = "auto"
