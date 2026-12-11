package deej

import (
	"strings"
	"testing"
)

func TestRedactPrivate(t *testing.T) {
	in := `open C:\Users\Jane Doe\AppData\x and C:/Users/Jane Doe/y, user JaneDoe`
	out := redactPrivate(in, `C:\Users\Jane Doe`, `PC\JaneDoe`)
	if strings.Contains(out, "Jane") {
		t.Errorf("not redacted: %s", out)
	}
	if !strings.Contains(out, `%USERPROFILE%\AppData\x`) || !strings.Contains(out, "<user>") {
		t.Errorf("unexpected: %s", out)
	}
	if got := redactPrivate("a bob job", "", "bob"); got != "a <user> job" {
		t.Errorf("short name: %q", got)
	}
}

func TestLineRing(t *testing.T) {
	var r lineRing
	for i := 0; i < 25; i++ {
		r.add(string(rune('a' + i)))
	}
	got := r.snapshot()
	if len(got) != rawLineCount || got[0] != "f" || got[len(got)-1] != "y" {
		t.Errorf("ring: %v", got)
	}
}
