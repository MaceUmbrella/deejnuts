package deej

import (
	"fmt"
	"testing"

	"go.uber.org/zap"
)

func benchSerialIO() *SerialIO {
	sio := &SerialIO{deej: &Deej{config: &CanonicalConfig{}}}
	// a consumer that drains, so moves never block
	ch := make(chan SliderMoveEvent, 64)
	go func() {
		for range ch {
		}
	}()
	sio.sliderMoveConsumers = []chan SliderMoveEvent{ch}
	return sio
}

func BenchmarkHandleLine(b *testing.B) {
	sio := benchSerialIO()
	logger := zap.NewNop().Sugar()
	lines := []string{"512|600|700|800|900\r\n", "512|601|700|800|900\r\n"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sio.handleLine(logger, lines[i&1])
	}
}

func BenchmarkParseSliderLine(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parseSliderLine("512|600|700|800|900\r\n")
	}
}

func TestParseSliderLineMatchesRegex(t *testing.T) {
	inputs := []string{
		"", "\r\n", "|\r\n", "1\r\n", "1|2\r\n", "1||2\r\n", "|1\r\n", "1|\r\n", "12345\r\n", "1234\r\n",
		"1|12345\r\n", "1\n", "1\r", "1", "1\r\nx", "1\r\n\r\n", "abc\r\n", "1|a\r\n", "1023|1024\r\n",
		"4558|925|41|643|220\r\n", "0|1023|512|0|0\r\n", " 1\r\n", "1 \r\n", "-1\r\n", "1|2|3|4|5|6|7|8\r\n",
		"\r1\r\n", "1\n\r\n", "1\r\r\n", "00|0001\r\n", "9999|9999\r\n",
	}
	for _, in := range inputs {
		want := expectedLinePattern.MatchString(in)
		ints, got := parseLineInts(in, nil)
		if got != want {
			t.Errorf("parseLineInts(%q) ok=%v, regex=%v", in, got, want)
		}
		if got && len(ints) == 0 {
			t.Errorf("parseLineInts(%q) gave no numbers", in)
		}
	}

	v, ok := parseSliderLine("1023|0\r\n")
	if !ok || len(v) != 2 || v[0] != 1 || v[1] != 0 {
		t.Errorf("parseSliderLine = %v %v", v, ok)
	}
	if _, ok := parseSliderLine("1023|1024\r\n"); ok {
		t.Error("1024 must be rejected by parseSliderLine")
	}
	if _, ok := parseSliderLine("5|6\n"); !ok {
		t.Error("bare LF must be accepted by parseSliderLine")
	}
	_ = fmt.Sprint
}
