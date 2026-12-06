package deej

import "testing"

func TestSliderVolume(t *testing.T) {
	yes := true
	three := 10
	cc := &CanonicalConfig{
		SliderCurve: curveLinear,
		SliderOptions: map[int]SliderOption{
			1: {Invert: &yes},
			2: {Curve: curveLog},
			3: {Deadzone: &three},
		},
	}

	cases := []struct {
		idx  int
		in   float32
		want float32
	}{
		{0, 0.5, 0.5},
		{1, 0.25, 0.75},
		{2, 0.5, 0.25},
		{3, 0.05, 0},
		{3, 0.95, 1},
		{3, 0.5, 0.5},
	}
	for _, c := range cases {
		if got := cc.sliderVolume(c.idx, c.in); got != c.want {
			t.Errorf("slider %d at %v: got %v, want %v", c.idx, c.in, got, c.want)
		}
	}

	cc.InvertSliders = true
	if got := cc.sliderVolume(0, 0.2); got != 0.8 {
		t.Errorf("global invert: got %v", got)
	}
}

func TestNewerVersion(t *testing.T) {
	if !newerVersion("v1.4.0", "v1.3.0") || newerVersion("v1.3.0", "v1.3.0") || newerVersion("v1.2.9", "v1.3") || newerVersion("v2.0.0", "") {
		t.Fatal("version comparison is wrong")
	}
	if !newerVersion("v1.10.0", "v1.9.3") {
		t.Fatal("numeric comparison is wrong")
	}
}
