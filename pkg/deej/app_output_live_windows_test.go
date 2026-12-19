package deej

import (
	"os"
	"testing"
)

// TestLiveAppEndpointRead reads the persisted output of explorer.exe (read only, changes nothing).
// Run: DEEJ_APP_OUTPUT_LIVE=1 go test ./pkg/deej -run TestLiveAppEndpointRead -v
func TestLiveAppEndpointRead(t *testing.T) {
	if os.Getenv("DEEJ_APP_OUTPUT_LIVE") == "" {
		t.Skip("set DEEJ_APP_OUTPUT_LIVE=1")
	}
	pids := pidsByExe(map[string]bool{"explorer.exe": true})["explorer.exe"]
	if len(pids) == 0 {
		t.Skip("explorer.exe is not running")
	}
	path, err := getAppEndpoint(pids[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("persisted endpoint of explorer.exe: %q", path)
}
