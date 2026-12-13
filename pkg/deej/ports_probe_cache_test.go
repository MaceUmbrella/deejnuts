package deej

import "testing"

func TestRememberProbe(t *testing.T) {
	if !rememberProbe([]ProbeResult{{Port: "COM1"}, {Port: "COM2"}}) {
		t.Fatal("clean probe of ports without a board must be remembered")
	}
	if !rememberProbe(nil) {
		t.Fatal("no ports: remember")
	}
	for _, msg := range []string{"port not found", portInUseMessage, "The parameter is incorrect."} {
		if rememberProbe([]ProbeResult{{Port: "COM1"}, {Port: "COM3", Error: msg}}) {
			t.Fatalf("a port that did not open (%q) must be probed again", msg)
		}
	}
}
