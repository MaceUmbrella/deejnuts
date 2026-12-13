package deej

import (
	"fmt"
	"time"
)

// Hearing protection. After the board (re)connects, every slider jumps to its position at once.
// A slider that would make the master volume much louder (lockJump or more) is locked: its sessions
// stay as they are and a popup asks the user to move the slider up and down (a "wiggle") to confirm.
// App sliders never lock: an app can only be as loud as the master, so they just ramp.

const (
	// a volume increase smaller than this is not ramped and does not lock a slider
	rampThreshold = 0.1

	// a master volume increase this large (or larger) locks the slider until it is confirmed
	lockJump = 0.3

	// the slider must move this far one way and then this far back to confirm
	wiggleDistance = 0.03

	wiggleEpsilon = 0.0001
)

// how long a lock waits for the wiggle. then the lower volume stays and the popup goes
var lockTimeout = 60 * time.Second

// sliderLock is the state of one locked slider
type sliderLock struct {
	title   string
	value   float32 // latest slider position
	anchor  float32 // position the first move is measured from
	dir     int     // direction of the first move: 1 up, -1 down, 0 none yet
	extreme float32 // furthest position in that direction
	pct     int     // percent shown in the popup
	timer   *time.Timer
}

// wiggle takes the next slider position and says if the slider moved one way and then back
func (l *sliderLock) wiggle(v float32) bool {
	l.value = v

	if l.dir == 0 {
		diff := v - l.anchor
		if diff >= wiggleDistance-wiggleEpsilon {
			l.dir, l.extreme = 1, v
		} else if -diff >= wiggleDistance-wiggleEpsilon {
			l.dir, l.extreme = -1, v
		}
		return false
	}

	if float32(l.dir)*(v-l.extreme) > 0 {
		l.extreme = v
		return false
	}
	return float32(l.dir)*(l.extreme-v) >= wiggleDistance-wiggleEpsilon
}

// gateDecision says what a slider event does to the sessions of its slider
type gateDecision struct {
	apply  bool // change the sessions
	smooth bool // ramp an increase
	capped bool // apply only to sessions the slider does not make louder (after a lock timeout)
}

// setLockPrompt sets how a locked slider is shown on screen
func (m *sessionMap) setLockPrompt(show func(slider int, title string, text string), hide func(slider int)) {
	m.rampLock.Lock()
	m.showLock, m.hideLock = show, hide
	m.rampLock.Unlock()
}

func lockPromptText(pct int) string {
	return fmt.Sprintf("Move the slider up and down to confirm %d%%", pct)
}

func percentOf(v float32) int {
	return int(v*100 + 0.5)
}

func (m *sessionMap) lockTitle(slider int) string {
	if name := m.deej.modes.nameFor(slider); name != "" {
		return name
	}
	if opt, ok := m.deej.config.SliderOptions[slider]; ok && opt.Name != "" {
		return opt.Name
	}
	return fmt.Sprintf("Slider %d", slider+1)
}

// gateSlider decides what a slider event does. settling is true in the window after a (re)connect
// or a config reload, when the readings jump every slider to its position
func (m *sessionMap) gateSlider(slider int, value float32, sessions []Session, settling bool) gateDecision {
	auto := m.deej.config.Automations

	louder, bigMasterJump := false, false
	for _, session := range sessions {
		rise := m.limited(session, value) - session.GetVolume()
		if rise >= rampThreshold {
			louder = true
		}
		if rise >= lockJump && session.Key() == masterSessionName {
			bigMasterJump = true
		}
	}

	// without the confirm popup: plain ramp
	if !auto.RampPickup {
		m.dropLock(slider)

		smooth := false
		if auto.SmoothVolume {
			smooth = settling || m.anyRamping(sessions)
		} else if settling && louder {
			m.rampNotice()
		}
		return gateDecision{apply: true, smooth: smooth}
	}

	m.rampLock.Lock()
	lock := m.locks[slider]

	var show func(int, string, string)
	var hide func(int)
	show, hide = m.showLock, m.hideLock
	text := ""

	var decision gateDecision
	switch {
	case lock == nil && settling:
		delete(m.capped, slider)
		if bigMasterJump {
			lock = &sliderLock{title: m.lockTitle(slider), value: value, anchor: value, pct: percentOf(value)}
			lock.timer = time.AfterFunc(lockTimeout, func() { m.expireLock(slider, lock) })
			m.locks[slider] = lock
			text = lockPromptText(lock.pct)
			m.logger.Infow("Slider locked until it is moved up and down", "slider", slider, "target", value)
		} else {
			decision = gateDecision{apply: true, smooth: auto.SmoothVolume}
		}

	case lock == nil:
		decision = gateDecision{apply: true, capped: m.capped[slider]}

	case settling:
		lock.value, lock.anchor, lock.dir = value, value, 0
		if pct := percentOf(value); pct != lock.pct {
			lock.pct = pct
			text = lockPromptText(pct)
		}

	case lock.wiggle(value):
		lock.timer.Stop()
		delete(m.locks, slider)
		decision = gateDecision{apply: true, smooth: auto.SmoothVolume}
		m.logger.Infow("Slider confirmed, volume goes to the slider", "slider", slider, "target", value)
		if hide != nil {
			defer hide(slider)
		}

	default:
		if pct := percentOf(value); pct != lock.pct {
			lock.pct = pct
			text = lockPromptText(pct)
		}
	}
	title := ""
	if lock != nil {
		title = lock.title
	}
	m.rampLock.Unlock()

	if text != "" {
		if show != nil {
			show(slider, title, text)
		} else {
			m.logger.Warnw("Slider is locked but no prompt can show", "slider", slider)
		}
	}
	return decision
}

// expireLock ends a lock that waited too long: the lower volume stays, the popup goes
func (m *sessionMap) expireLock(slider int, lock *sliderLock) {
	m.rampLock.Lock()
	if m.locks[slider] != lock {
		m.rampLock.Unlock()
		return
	}
	delete(m.locks, slider)
	m.capped[slider] = true
	hide := m.hideLock
	m.rampLock.Unlock()

	m.logger.Infow("Slider was not confirmed in time, volume stays low", "slider", slider)
	if hide != nil {
		hide(slider)
	}
}

// dropLock removes the lock of a slider, for example when the confirm popup is turned off
func (m *sessionMap) dropLock(slider int) {
	m.rampLock.Lock()
	lock := m.locks[slider]
	delete(m.locks, slider)
	delete(m.capped, slider)
	hide := m.hideLock
	m.rampLock.Unlock()

	if lock != nil {
		lock.timer.Stop()
		if hide != nil {
			hide(slider)
		}
	}
}

// isLocked tells if a slider waits for its wiggle
func (m *sessionMap) isLocked(slider int) bool {
	m.rampLock.Lock()
	defer m.rampLock.Unlock()
	return m.locks[slider] != nil
}

// isCapped tells if a slider's lock timed out: it may only make its sessions quieter
func (m *sessionMap) isCapped(slider int) bool {
	m.rampLock.Lock()
	defer m.rampLock.Unlock()
	return m.capped[slider]
}

// anyRamping tells if one of the sessions is still ramping up. a small move of the slider then
// must not cut the ramp short and jump to the target
func (m *sessionMap) anyRamping(sessions []Session) bool {
	m.rampLock.Lock()
	defer m.rampLock.Unlock()
	now := time.Now()
	for _, session := range sessions {
		if now.Before(m.rampUntil[session]) {
			return true
		}
	}
	return false
}

// rampNotice warns, once in a while, that the board made apps louder at once
func (m *sessionMap) rampNotice() {
	m.rampLock.Lock()
	if time.Since(m.lastRampNotice) < 10*time.Second {
		m.rampLock.Unlock()
		return
	}
	m.lastRampNotice = time.Now()
	m.rampLock.Unlock()

	m.deej.notifier.Notify("Volume changed fast",
		"The board made some apps louder at once. To protect your ears, turn on smooth volume in Automations.")
}

// currentTargetVolume gives the volume of the first session of a slider's targets, as it is now
func (m *sessionMap) currentTargetVolume(slider int) (float32, bool) {
	targets, ok := m.targetsFor(slider)
	if !ok {
		return 0, false
	}
	for _, target := range targets {
		for _, resolved := range m.resolveTarget(target) {
			if sessions, found := m.get(resolved); found && len(sessions) > 0 {
				return sessions[0].GetVolume(), true
			}
		}
	}
	return 0, false
}
