package deej

import (
	"reflect"
	"testing"
	"time"
)

type fakeMic struct{ muted bool }

func (f *fakeMic) Muted() (bool, error) { return f.muted, nil }
func (f *fakeMic) SetMuted(m bool) error {
	f.muted = m
	return nil
}

// keySequence reports the key as down for n polls, and checks the mic state at each poll
func keySequence(n int, onPoll func(i int)) func() bool {
	i := 0
	return func() bool {
		onPoll(i)
		i++
		return i <= n
	}
}

func TestMicPushTalk(t *testing.T) {
	mic := &fakeMic{muted: false}
	p := &micPushState{mic: mic}
	if err := p.Configure(micPushTalk); err != nil {
		t.Fatal(err)
	}
	if !mic.muted {
		t.Fatal("talk mode must mute the mic at rest")
	}
	var seen []bool
	down := keySequence(3, func(int) { seen = append(seen, mic.muted) })
	if err := p.Press(down, func(time.Duration) {}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seen, []bool{false, false, false, false}) {
		t.Errorf("mic must be on while the key is held, got muted=%v", seen)
	}
	if !mic.muted {
		t.Error("mic must be muted again after release")
	}
	// turning the feature off puts back the state from before (unmuted)
	if err := p.Configure(""); err != nil {
		t.Fatal(err)
	}
	if mic.muted {
		t.Error("the old state (on) must come back")
	}
}

func TestMicPushMute(t *testing.T) {
	mic := &fakeMic{muted: false}
	p := &micPushState{mic: mic}
	p.Configure(micPushMute)
	if mic.muted {
		t.Fatal("mute mode keeps the mic on at rest")
	}
	var seen []bool
	p.Press(keySequence(2, func(int) { seen = append(seen, mic.muted) }), func(time.Duration) {})
	if !reflect.DeepEqual(seen, []bool{true, true, true}) || mic.muted {
		t.Errorf("held: %v, after: muted=%v", seen, mic.muted)
	}
}

func TestMicPushKeepsUserStateAndToggle(t *testing.T) {
	mic := &fakeMic{muted: true} // the user had the mic muted
	p := &micPushState{mic: mic}
	p.Configure(micPushMute)
	if !mic.muted {
		t.Fatal("mute mode keeps the user's state at rest")
	}
	// the toggle changes the resting state
	rest, _ := p.ToggleRest()
	if rest || mic.muted {
		t.Error("toggle must unmute and set the resting state to on")
	}
	// the toggle while the key is held only changes the resting state
	p.Press(keySequence(1, func(i int) {
		if i == 0 {
			p.ToggleRest()
			if !mic.muted {
				t.Error("held state must not change by the toggle")
			}
		}
	}), func(time.Duration) {})
	if !mic.muted {
		t.Error("after release the new resting state (muted) must apply")
	}
	// the feature turns off: the state from before it turned on (muted) comes back
	p.Configure("")
	if !mic.muted {
		t.Error("previous state must come back")
	}
	if p.Active() {
		t.Error("must be off")
	}
}

func TestMicPushModeChangeAndShutdown(t *testing.T) {
	mic := &fakeMic{muted: false}
	p := &micPushState{mic: mic}
	p.Configure(micPushTalk)
	p.Configure(micPushMute) // talk -> mute: the user's state (on) is the rest state
	if mic.muted {
		t.Error("mute mode must restore the user's state at rest")
	}
	p.Configure(micPushTalk)
	p.Shutdown()
	if mic.muted {
		t.Error("shutdown must put back the old state")
	}
	// Press while off does nothing
	if err := p.Press(func() bool { return false }, func(time.Duration) {}); err != nil || mic.muted {
		t.Error("press while off must do nothing")
	}
}

func TestNormalizeMicPushMode(t *testing.T) {
	cases := []struct{ shortcut, mode, want string }{
		{"", "talk", ""}, {"ctrl+t", "", micPushTalk}, {"ctrl+t", "MUTE", micPushMute}, {"ctrl+t", "other", micPushTalk},
	}
	for _, c := range cases {
		if got := normalizeMicPushMode(c.shortcut, c.mode); got != c.want {
			t.Errorf("%q %q = %q, want %q", c.shortcut, c.mode, got, c.want)
		}
	}
}

func TestValidateNewShortcuts(t *testing.T) {
	ec := defaultEditableConfig()
	ec.Hotkeys.MicPush = "ctrl+alt+t"
	ec.Hotkeys.AddFocused = "ctrl+alt+a"
	if err := validateNewShortcuts(&ec); err != nil {
		t.Errorf("valid: %v", err)
	}
	ec.Hotkeys.AddFocused = "alt+ctrl+t" // same as push, other order
	if err := validateNewShortcuts(&ec); err == nil {
		t.Error("same as the push key must fail")
	}
	ec.Hotkeys.AddFocused = ec.Hotkeys.Pause
	if err := validateNewShortcuts(&ec); err == nil {
		t.Error("same as pause must fail")
	}
	ec.Hotkeys.AddFocused = ""
	ec.Hotkeys.MicPushMode = "sing"
	if err := validateNewShortcuts(&ec); err == nil {
		t.Error("bad mode must fail")
	}
}

func TestHotkeysNewKeysRoundTrip(t *testing.T) {
	h := hotkeysFromMap(map[string]string{"mic_push": " Ctrl+T ", "mic_push_mode": "MUTE", "add_focused": "ctrl+alt+a", "add_focused_slider": "2"})
	if h.MicPush != "ctrl+t" || h.MicPushMode != micPushMute || h.AddFocused != "ctrl+alt+a" || h.AddFocusedSlider != 2 {
		t.Errorf("%+v", h)
	}
	old := hotkeysFromMap(map[string]string{"pause": "ctrl+alt+p"})
	if old.MicPush != "" || old.MicPushMode != micPushTalk || old.AddFocusedSlider != 0 {
		t.Errorf("old config defaults: %+v", old)
	}
}

// the feature turns off while the key is held: after release the state from before comes back
func TestMicPushOffWhileHeld(t *testing.T) {
	mic := &fakeMic{muted: true}
	p := &micPushState{mic: mic}
	if err := p.Configure(micPushTalk); err != nil {
		t.Fatal(err)
	}
	down := keySequence(2, func(i int) {
		if i == 1 {
			if err := p.Configure(""); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err := p.Press(down, func(time.Duration) {}); err != nil {
		t.Fatal(err)
	}
	if !mic.muted {
		t.Error("the mic was muted before the feature turned on, so it must be muted after release")
	}
}
