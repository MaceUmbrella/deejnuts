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

func TestReconnectSlowEveryIsNotFaster(t *testing.T) {
	if reconnectSlowEvery < 3*time.Second || reconnectSlowEvery <= reconnectFastEvery {
		t.Fatalf("slow interval too short: %v", reconnectSlowEvery)
	}
}

func TestRefreshWait(t *testing.T) {
	if refreshWait(0) != refreshIdleWait || refreshWait(-1) != refreshIdleWait {
		t.Fatal("off must wait for a reload, not poll")
	}
	if refreshWait(30) != 30*time.Second {
		t.Fatal("interval in seconds")
	}
}

func TestAutoNextDelay(t *testing.T) {
	if autoNextDelay(true, false, true, "Game") != autoSwitchIdlePoll {
		t.Fatal("paused must back off")
	}
	if autoNextDelay(false, true, true, "Game") != autoSwitchIdlePoll {
		t.Fatal("locked must back off")
	}
	if autoNextDelay(false, false, true, "Game") != autoSwitchPoll {
		t.Fatal("active apps mode must poll fast")
	}
}

func TestAutoIdlePoll(t *testing.T) {
	if autoIdlePoll(false, defaultModeName) != autoSwitchIdlePoll {
		t.Fatal("no apps and default mode must back off")
	}
	if autoIdlePoll(true, defaultModeName) != autoSwitchPoll || autoIdlePoll(false, "Game") != autoSwitchPoll {
		t.Fatal("must poll fast when a mode can end or switch")
	}
}
