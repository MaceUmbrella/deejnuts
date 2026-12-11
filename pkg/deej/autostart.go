package deej

import (
	"strconv"
	"strings"
)

// markerDecision reports whether the installer marker is new since the last time it was applied.
// stored is the applied file's text ("" if missing); the old format "1" never matches
func markerDecision(stored string, markerMtime int64) bool {
	return strings.TrimSpace(stored) != strconv.FormatInt(markerMtime, 10)
}
