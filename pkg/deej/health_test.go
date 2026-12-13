package deej

import (
	"testing"
	"time"
)

func TestRepeatsLine(t *testing.T) {
	if !repeatsLine([]int{500, 0, 1023}, []int{503, 0, 1020}) {
		t.Error("small ADC noise must count as a repeat")
	}
	if repeatsLine([]int{500, 0}, []int{520, 0}) {
		t.Error("a moved slider must not count as a repeat")
	}
	if repeatsLine(nil, []int{500}) || repeatsLine([]int{1, 2}, []int{1}) {
		t.Error("a first line or a new slider count is not a repeat")
	}
}

func TestSendsSlowly(t *testing.T) {
	cases := []struct {
		rate, quiet float64
		want        bool
	}{
		{1, 1, false},  // send-on-change board at rest: one heartbeat a second
		{2, 0, true},   // old sketch with a long delay while a slider moves
		{0, 0, false},  // nothing yet
		{90, 0, false}, // streaming board
		{4, 0.75, false},
	}
	for _, c := range cases {
		if got := sendsSlowly(c.rate, c.quiet); got != c.want {
			t.Errorf("sendsSlowly(%v, %v) = %v, want %v", c.rate, c.quiet, got, c.want)
		}
	}
}

// a board that sends one unchanged line a second gets no "sends data slowly" warning
func TestHeartbeatBoardIsNotSlow(t *testing.T) {
	var h boardHealth
	for i := 0; i < 3; i++ {
		h.rateStarted = time.Now().Add(-time.Second) // each line closes a one-second window
		h.recordLine(true, []int{512, 300})
	}
	if h.linesPerSecond > 1.5 || h.quietShare != 1 {
		t.Fatalf("rate %v, quiet share %v: want about 1 line a second, all repeats", h.linesPerSecond, h.quietShare)
	}
	if sendsSlowly(h.linesPerSecond, h.quietShare) {
		t.Error("a heartbeat board must not be called slow")
	}
}
