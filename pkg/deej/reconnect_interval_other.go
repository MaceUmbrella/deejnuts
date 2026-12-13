//go:build !windows

package deej

import "time"

// reconnectSlowEvery is the wait between port checks after the fast window. there is no device
// change signal on this OS, so the loop must look at the ports itself
const reconnectSlowEvery = 3 * time.Second
