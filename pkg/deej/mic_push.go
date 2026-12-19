package deej

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// push-to-talk and push-to-mute for the default microphone.
//
// RegisterHotKey tells us only when the key goes down, so Press sets the held state and then polls
// the key until it is up. The "resting state" is the mute state when the key is not held:
//   - mode "talk": the microphone is muted at rest, and on while the key is held
//   - mode "mute": the microphone keeps the user's own state at rest, and is muted while the key is held
//
// The microphone mute toggle (tray row and shortcut) does not fight this: while the feature is on
// it changes the resting state. When the feature turns off, or deej quits, the mute state from
// before the feature turned on comes back.

// micPushPollEvery is how often Press looks at the key
const micPushPollEvery = 30 * time.Millisecond

// micControl reads and sets the mute state of the microphone
type micControl interface {
	Muted() (bool, error)
	SetMuted(bool) error
}

// systemMic is the default capture device of Windows
type systemMic struct{}

func (systemMic) Muted() (bool, error)  { return micMuted() }
func (systemMic) SetMuted(m bool) error { return setMicMuted(m) }

type micPushState struct {
	lock     sync.Mutex
	mic      micControl // nil = systemMic
	mode     string     // "" = off, else micPushTalk or micPushMute
	previous bool       // mute state from before the feature turned on
	rest     bool       // mute state when the key is not held
	holding  bool
}

func (p *micPushState) device() micControl {
	if p.mic == nil {
		return systemMic{}
	}
	return p.mic
}

// normalizeMicPushMode returns the mode that is on for a shortcut and mode setting ("" = off)
func normalizeMicPushMode(shortcut, mode string) string {
	if strings.TrimSpace(shortcut) == "" {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(mode), micPushMute) {
		return micPushMute
	}
	return micPushTalk
}

// Active tells if push-to-talk or push-to-mute is on
func (p *micPushState) Active() bool {
	p.lock.Lock()
	defer p.lock.Unlock()
	return p.mode != ""
}

// Configure turns the feature on, off or to another mode. mode "" = off
func (p *micPushState) Configure(mode string) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	if mode == p.mode {
		return nil
	}
	dev := p.device()
	// leaving the old mode: the mute state from before comes back
	if p.mode != "" && !p.holding {
		if err := dev.SetMuted(p.previous); err != nil {
			return err
		}
	}
	wasOn := p.mode != ""
	p.mode = mode
	if mode == "" {
		return nil
	}
	if !wasOn {
		muted, err := dev.Muted()
		if err != nil {
			p.mode = ""
			return err
		}
		p.previous = muted
	}
	p.rest = p.previous
	if mode == micPushTalk {
		p.rest = true
	}
	if p.holding {
		return nil
	}
	return dev.SetMuted(p.rest)
}

// Shutdown puts back the mute state from before the feature turned on (deej quits)
func (p *micPushState) Shutdown() error {
	return p.Configure("")
}

// ToggleRest is the microphone mute toggle while the feature is on: it changes the resting state.
// it returns the new resting state
func (p *micPushState) ToggleRest() (bool, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.rest = !p.rest
	if !p.holding {
		if err := p.device().SetMuted(p.rest); err != nil {
			p.rest = !p.rest
			return p.rest, err
		}
	}
	return p.rest, nil
}

// Press runs when the key goes down. it sets the held state, waits until keyDown says the key is
// up, then sets the resting state. It blocks while the key is held
func (p *micPushState) Press(keyDown func() bool, sleep func(time.Duration)) error {
	p.lock.Lock()
	if p.mode == "" || p.holding {
		p.lock.Unlock()
		return nil
	}
	p.holding = true
	held := p.mode == micPushMute // muted while held in mute mode, on while held in talk mode
	err := p.device().SetMuted(held)
	p.lock.Unlock()

	for keyDown() {
		sleep(micPushPollEvery)
	}

	p.lock.Lock()
	defer p.lock.Unlock()
	p.holding = false
	if p.mode == "" {
		// the feature turned off while the key was held: Configure("") skipped the restore, so do it now
		if e := p.device().SetMuted(p.previous); e != nil {
			return e
		}
		return err
	}
	if e := p.device().SetMuted(p.rest); e != nil {
		return e
	}
	return err
}

// applyMicPush makes the feature match the config. it runs after every config load
func (d *Deej) applyMicPush() {
	hk := d.config.Hotkeys
	mode := normalizeMicPushMode(hk.MicPush, hk.MicPushMode)
	if !micSupported || !validHotkey(hk.MicPush) {
		mode = ""
	}
	if err := d.micPush.Configure(mode); err != nil {
		d.logger.Warnw("Could not set the microphone push mode", "mode", mode, "error", err)
	}
}

// validateNewShortcuts checks the microphone push key and the add app shortcut: valid, and not
// the same as another shortcut
func validateNewShortcuts(ec *EditableConfig) error {
	hk := ec.Hotkeys
	for _, s := range []struct{ shortcut, what string }{{hk.MicPush, "microphone push key"}, {hk.AddFocused, "add app shortcut"}} {
		if v := strings.TrimSpace(s.shortcut); v != "" && !validHotkey(v) {
			return fmt.Errorf("The %s is not valid. Use modifier keys and one key, for example ctrl+shift+t.", s.what)
		}
	}
	switch strings.ToLower(strings.TrimSpace(hk.MicPushMode)) {
	case "", micPushTalk, micPushMute:
	default:
		return fmt.Errorf("The microphone push mode must be talk or mute.")
	}
	if hk.AddFocusedSlider < 0 {
		return fmt.Errorf("The slider for new apps is not valid.")
	}
	others := []struct{ shortcut, what string }{
		{hk.Pause, "the pause shortcut"}, {hk.SwitchOutput, "the sound output shortcut"}, {hk.MicMute, "the microphone shortcut"},
		{hk.NextMode, "the next mode shortcut"}, {hk.PreviousMode, "the previous mode shortcut"},
	}
	for _, s := range []struct{ shortcut, what string }{{hk.MicPush, "The microphone push key"}, {hk.AddFocused, "The add app shortcut"}} {
		k := hotkeyKey(s.shortcut)
		if k == "" {
			continue
		}
		for _, o := range others {
			if hotkeyKey(o.shortcut) == k {
				return fmt.Errorf("%s is the same as %s. Use a different shortcut.", s.what, o.what)
			}
		}
	}
	if k := hotkeyKey(hk.MicPush); k != "" && k == hotkeyKey(hk.AddFocused) {
		return fmt.Errorf("The microphone push key and the add app shortcut must be different.")
	}
	return nil
}
