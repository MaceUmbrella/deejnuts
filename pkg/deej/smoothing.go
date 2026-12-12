package deej

// smoothingPreset is one named pair of the smoothing settings. the settings window shows the
// preset that matches the saved values (no config key), or "custom" when none matches
type smoothingPreset struct {
	Name        string  `json:"name"`
	Label       string  `json:"label"`
	Text        string  `json:"text"`
	NoiseLevel  string  `json:"noiseReduction"`
	RampSeconds float64 `json:"rampSeconds"`
}

// smoothingPresets lists the presets. "smooth" holds the default values
var smoothingPresets = []smoothingPreset{
	{"instant", "Instant", "Sliders react at once. Volume changes fast after a reconnect.", "low", 0.5},
	{"smooth", "Smooth", "The default. Balanced noise filter and a short ramp.", "default", defaultRampSeconds},
	{"heavy", "Heavy", "Strong noise filter and a long ramp. Use it for a noisy board.", "high", 5},
}

// smoothingPresetFor returns the name of the preset that matches the values, or "custom"
func smoothingPresetFor(noise string, rampSeconds float64) string {
	rampSeconds = clampRampSeconds(rampSeconds)
	for _, p := range smoothingPresets {
		if p.NoiseLevel == noise && p.RampSeconds == rampSeconds {
			return p.Name
		}
	}
	return "custom"
}
