package deej

import "testing"

func TestSmoothingPresetFor(t *testing.T) {
	for _, p := range smoothingPresets {
		if got := smoothingPresetFor(p.NoiseLevel, p.RampSeconds); got != p.Name {
			t.Errorf("values of %s give %s", p.Name, got)
		}
	}
	if smoothingPresetFor("default", defaultRampSeconds) != "smooth" {
		t.Error("the default values must be the smooth preset")
	}
	// a ramp that is not set (0) means the default
	if got := smoothingPresetFor("default", 0); got != "smooth" {
		t.Errorf("unset ramp gives %s", got)
	}
	for _, c := range []struct {
		noise string
		secs  float64
	}{{"high", 2}, {"low", 3}, {"default", 5}} {
		if got := smoothingPresetFor(c.noise, c.secs); got != "custom" {
			t.Errorf("%v gives %s", c, got)
		}
	}
}
