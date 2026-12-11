package deej

import (
	"os"
	"testing"
)

// TestLiveListOutputs lists the real playback devices (read only, changes nothing).
// Run: DEEJ_OUTPUT_LIVE=1 go test ./pkg/deej -run TestLiveListOutputs -v
func TestLiveListOutputs(t *testing.T) {
	if os.Getenv("DEEJ_OUTPUT_LIVE") == "" {
		t.Skip("set DEEJ_OUTPUT_LIVE=1")
	}
	for i := 0; i < 50; i++ {
		devices, current, err := listOutputs()
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			t.Logf("current %q, %d devices: %v", current, len(devices), devices)
		}
		if current == "" || len(devices) == 0 {
			t.Fatalf("no devices or no default: %q %v", current, devices)
		}
	}
}
