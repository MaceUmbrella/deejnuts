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
	configKeySliderOptions  = "slider_options"
)

// SliderOption overrides the global invert, curve and deadzone for one slider.
// nil / empty fields follow the global setting
type SliderOption struct {
	Name     string `json:"name,omitempty"` // shown in the volume popup and the settings, e.g. "Games"
	Invert   *bool  `json:"invert,omitempty"`
	Curve    string `json:"curve,omitempty"`
	Deadzone *int   `json:"deadzone,omitempty"`
}

func validCurve(c string) bool {
	return c == curveLinear || c == curveLog || c == curveExp
}

// parseSliderOptions reads the "slider_options" block: {0: {invert: true, curve: log, deadzone: 3}}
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
			s := strings.ToLower(strings.TrimSpace(toString(v)))
			switch strings.ToLower(k) {
			case "name":
				opt.Name = cleanSliderName(toString(v))
			case "invert":
				if b, err := strconv.ParseBool(s); err == nil {
					opt.Invert = &b
				}
			case "curve":
				if validCurve(s) {
					opt.Curve = s
				}
			case "deadzone":
				if n, err := strconv.Atoi(s); err == nil {
					n = clampInt(n, 0, 25)
					opt.Deadzone = &n
				}
			}
		}
		result[idx] = opt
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

// sliderVolume turns a raw slider position (0..1) into the volume deej applies for that slider:
// deadzone at both ends, then invert, then the response curve
func (cc *CanonicalConfig) sliderVolume(idx int, position float32) float32 {
	invert := cc.InvertSliders
	curve := cc.SliderCurve
	deadzone := cc.SliderDeadzone

	if opt, ok := cc.SliderOptions[idx]; ok {
		if opt.Invert != nil {
			invert = *opt.Invert
		}
		if opt.Curve != "" {
			curve = opt.Curve
		}
		if opt.Deadzone != nil {
			deadzone = *opt.Deadzone
		}
	}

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
