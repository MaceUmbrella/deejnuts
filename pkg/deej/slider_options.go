package deej

import (
	"math"
	"strconv"
	"strings"

	"github.com/omriharel/deej/pkg/deej/util"
)

// how a slider's position maps to volume
const (
	curveLinear = "linear"
	curveLog    = "log" // finer control at low volume (like an audio-taper pot)
	curveExp    = "exp" // finer control at high volume
)

const (
	configKeySliderCurve    = "slider_curve"
	configKeySliderDeadzone = "slider_deadzone"
	configKeyModeSliderEnds = "mode_slider_ends"
	configKeySliderOptions  = "slider_options"

	defaultModeSliderEnds = 15
)

// SliderOption holds what is set for one slider. Since 1.4.0 only the name: curve, dead zone and
// invert are global (older per-slider values in the config are ignored and dropped on save)
type SliderOption struct {
	Name string `json:"name,omitempty"` // shown in the volume popup and the settings, e.g. "Games"

	ShortName   string `json:"shortName,omitempty"`   // shorthand for the volume popup, e.g. "G"
	HideInPopup bool   `json:"hideInPopup,omitempty"` // this slider never shows in the volume popup
}

const maxShortNameRunes = 12

func validCurve(c string) bool {
	return c == curveLinear || c == curveLog || c == curveExp
}

// parseSliderOptions reads the "slider_options" block: {0: {name: Games}}
func parseSliderOptions(raw map[string]interface{}) map[int]SliderOption {
	result := map[int]SliderOption{}

	for key, value := range raw {
		idx, err := strconv.Atoi(key)
		if err != nil || idx < 0 {
			continue
		}
		fields, ok := value.(map[string]interface{})
		if !ok {
			continue
		}

		var opt SliderOption
		for k, v := range fields {
			if strings.EqualFold(k, "name") {
				opt.Name = cleanSliderName(toString(v))
			}
			if strings.EqualFold(k, "short_name") {
				opt.ShortName = cleanShortName(toString(v))
			}
			if strings.EqualFold(k, "hide_in_popup") {
				opt.HideInPopup, _ = strconv.ParseBool(toString(v))
			}
		}
		if opt.Name != "" || opt.ShortName != "" || opt.HideInPopup {
			result[idx] = opt
		}
	}

	return result
}

// cleanSliderName trims a custom slider name to one short line
func cleanSliderName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > 32 {
		name = string(r[:32])
	}
	return name
}

// cleanShortName trims a popup shorthand to one short line (12 characters)
func cleanShortName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > maxShortNameRunes {
		name = strings.TrimSpace(string(r[:maxShortNameRunes]))
	}
	return name
}

func toString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

// sliderVolume turns a raw slider position (0..1) into the volume deej applies: deadzone at both
// ends, then invert, then the response curve. the same for every slider (idx is kept for callers)
func (cc *CanonicalConfig) sliderVolume(_ int, position float32) float32 {
	invert := cc.InvertSliders
	curve := cc.SliderCurve
	deadzone := cc.SliderDeadzone

	v := float64(position)

	if deadzone > 0 {
		dz := float64(deadzone) / 100
		v = (v - dz) / (1 - 2*dz)
		v = math.Max(0, math.Min(1, v))
	}

	if invert {
		v = 1 - v
	}

	switch curve {
	case curveLog:
		v = v * v
	case curveExp:
		v = math.Sqrt(v)
	}

	return util.NormalizeScalar(float32(v))
}
