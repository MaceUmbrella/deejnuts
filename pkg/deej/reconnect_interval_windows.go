package deej

import "time"

// reconnectSlowEvery is the wait between port checks after the fast window. on Windows a device
// change message wakes the loop at once, so the timer is only a safety net
const reconnectSlowEvery = 15 * time.Second
