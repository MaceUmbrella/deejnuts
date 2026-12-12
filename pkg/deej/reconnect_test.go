package deej

import (
	"testing"
	"time"
)

func TestReconnectPollInterval(t *testing.T) {
	if got := reconnectPollInterval(0); got != reconnectFastEvery {
		t.Fatalf("right after a trigger: %v", got)
	}
	if got := reconnectPollInterval(reconnectFastWindow - time.Millisecond); got != reconnectFastEvery {
		t.Fatalf("inside the fast window: %v", got)
	}
	if got := reconnectPollInterval(reconnectFastWindow); got != reconnectSlowEvery {
		t.Fatalf("after the fast window: %v", got)
	}
}

func TestNotifyDeviceChangeNeverBlocks(t *testing.T) {
	for i := 0; i < 5; i++ {
		notifyDeviceChange()
	}
	<-deviceChangeSignal
}

func TestAutoIdlePoll(t *testing.T) {
	if autoIdlePoll(false, defaultModeName) != autoSwitchIdlePoll {
		t.Fatal("no apps and default mode must back off")
	}
	if autoIdlePoll(true, defaultModeName) != autoSwitchPoll || autoIdlePoll(false, "Game") != autoSwitchPoll {
		t.Fatal("must poll fast when a mode can end or switch")
	}
}
