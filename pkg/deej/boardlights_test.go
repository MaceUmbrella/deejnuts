package deej

import (
	"reflect"
	"testing"
)

func TestBoardLightCommands(t *testing.T) {
	cases := []struct {
		mode   string
		paused bool
		want   []string
	}{
		{"normal", false, []string{"L0", "P0"}},
		{"normal", true, []string{"L0", "P0"}},
		{"", false, []string{"L0", "P0"}},
		{"nonsense", false, []string{"L0", "P0"}},
		{"off", true, []string{"L1", "P0"}},
		{"modes", false, []string{"L2", "P0"}},
		{" MODES ", true, []string{"L2", "P1"}},
	}
	for _, c := range cases {
		if got := boardLightCommands(c.mode, c.paused); !reflect.DeepEqual(got, c.want) {
			t.Errorf("boardLightCommands(%q, %v) = %v, want %v", c.mode, c.paused, got, c.want)
		}
	}
}

func TestBlinkCount(t *testing.T) {
	for zone, want := range map[int]int{-1: 1, 0: 1, 1: 2, 2: 3, 8: 9, 9: 9, 40: 9} {
		if got := blinkCount(zone); got != want {
			t.Errorf("blinkCount(%d) = %d, want %d", zone, got, want)
		}
	}
}

func TestNormalizeBoardLights(t *testing.T) {
	if normalizeBoardLights("OFF") != "off" || normalizeBoardLights("x") != "normal" || !validBoardLights("") || validBoardLights("x") {
		t.Error("unexpected board lights normalization")
	}
}
