package deej

import (
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

type fakeSession struct {
	key string
	mu  sync.Mutex
	vol float32
}

func (f *fakeSession) GetVolume() float32 { f.mu.Lock(); defer f.mu.Unlock(); return f.vol }
func (f *fakeSession) SetVolume(v float32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vol = v
	return nil
}
func (f *fakeSession) Key() string { return f.key }
func (f *fakeSession) Release()    {}

type fakeNotifier struct {
	mu    sync.Mutex
	count int
}

func (n *fakeNotifier) Notify(title, message string) { n.mu.Lock(); n.count++; n.mu.Unlock() }

type lockUI struct {
	mu    sync.Mutex
	shown map[int]string
	hides int
}

func newTestMap(t *testing.T, pickup bool, sessions map[string]*fakeSession, sliders map[int]string) (*sessionMap, *lockUI, *fakeNotifier) {
	t.Helper()
	cfg := &CanonicalConfig{SliderMapping: newSliderMap(), SliderOptions: map[int]SliderOption{}}
	cfg.Automations = defaultAutomations()
	cfg.Automations.RampPickup = pickup
	cfg.Automations.RampSeconds = 0.5
	for idx, target := range sliders {
		cfg.SliderMapping.set(idx, []string{target})
	}
	notifier := &fakeNotifier{}
	d := &Deej{logger: zap.NewNop().Sugar(), config: cfg, notifier: notifier}
	d.serial = &SerialIO{deej: d, logger: d.logger}

	m, _ := newSessionMap(d, d.logger, nil)
	m.lastSessionRefresh = time.Now()
	for _, s := range sessions {
		m.add(s)
	}
	ui := &lockUI{shown: map[int]string{}}
	m.setLockPrompt(func(slider int, title, text string) {
		ui.mu.Lock()
		ui.shown[slider] = title + "|" + text
		ui.mu.Unlock()
	}, func(slider int) {
		ui.mu.Lock()
		delete(ui.shown, slider)
		ui.hides++
		ui.mu.Unlock()
	})
	return m, ui, notifier
}

func (u *lockUI) get(slider int) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.shown[slider]
}

func settle(m *sessionMap, on bool) {
	m.deej.serial.stateLock.Lock()
	if on {
		m.deej.serial.settleUntil = time.Now().Add(time.Minute)
	} else {
		m.deej.serial.settleUntil = time.Time{}
	}
	m.deej.serial.stateLock.Unlock()
}

func TestWiggle(t *testing.T) {
	l := &sliderLock{anchor: 0.5}
	steps := []struct {
		v    float32
		want bool
	}{{0.52, false}, {0.54, false}, {0.58, false}, {0.56, false}, {0.54, true}}
	for i, s := range steps {
		if got := l.wiggle(s.v); got != s.want {
			t.Fatalf("step %d (%v): got %v want %v", i, s.v, got, s.want)
		}
	}

	// moving one way only never confirms
	l = &sliderLock{anchor: 0.5}
	for _, v := range []float32{0.45, 0.4, 0.3, 0.1, 0} {
		if l.wiggle(v) {
			t.Fatal("one-way move confirmed")
		}
	}
	// down first, then up
	if !l.wiggle(0.04) {
		t.Fatal("down then up did not confirm")
	}
}

func TestLockedSliderWaitsForWiggle(t *testing.T) {
	music := &fakeSession{key: masterSessionName, vol: 0.2}
	quiet := &fakeSession{key: "discord.exe", vol: 0.9}
	m, ui, _ := newTestMap(t, true,
		map[string]*fakeSession{"a": music, "b": quiet},
		map[int]string{0: masterSessionName, 1: "discord.exe"})

	// the board connects: slider 0 would be much louder, slider 1 quieter
	settle(m, true)
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.85})
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 1, PercentValue: 0.5})

	if music.GetVolume() != 0.2 {
		t.Fatalf("louder slider changed the app: %v", music.GetVolume())
	}
	if quiet.GetVolume() != 0.5 {
		t.Fatalf("quieter slider was not applied at once: %v", quiet.GetVolume())
	}
	if !m.isLocked(0) || m.isLocked(1) {
		t.Fatal("wrong lock state")
	}
	if got := ui.get(0); got != "Slider 1|Move the slider up and down to confirm 85%" {
		t.Fatalf("popup: %q", got)
	}

	// readings during the settle window and plain noise after it change nothing
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.9})
	settle(m, false)
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.95})
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 1.0})
	if music.GetVolume() != 0.2 || !m.isLocked(0) {
		t.Fatalf("one-way move unlocked: vol %v", music.GetVolume())
	}

	// back by 3 points or more: confirmed, then a ramp to the slider
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.9})
	if m.isLocked(0) {
		t.Fatal("still locked after the wiggle")
	}
	if ui.get(0) != "" {
		t.Fatal("popup row still shown")
	}
	if v := music.GetVolume(); v > 0.5 {
		t.Fatalf("volume jumped instead of ramping: %v", v)
	}
	time.Sleep(900 * time.Millisecond)
	if v := music.GetVolume(); v < 0.89 || v > 0.91 {
		t.Fatalf("ramp did not reach the slider: %v", v)
	}
}

func TestLockTimeoutKeepsLowVolume(t *testing.T) {
	old := lockTimeout
	lockTimeout = 40 * time.Millisecond
	defer func() { lockTimeout = old }()

	s := &fakeSession{key: masterSessionName, vol: 0.2}
	m, ui, _ := newTestMap(t, true, map[string]*fakeSession{"a": s}, map[int]string{0: masterSessionName})

	settle(m, true)
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 1})
	settle(m, false)
	time.Sleep(150 * time.Millisecond)

	if m.isLocked(0) || ui.get(0) != "" {
		t.Fatal("lock or popup stayed after the timeout")
	}
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 1})
	if s.GetVolume() != 0.2 {
		t.Fatalf("a louder slider changed the app after the timeout: %v", s.GetVolume())
	}
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.1})
	if s.GetVolume() != 0.1 {
		t.Fatalf("a quieter slider was not followed: %v", s.GetVolume())
	}
}

// only a big master jump locks: app sliders and small master jumps just ramp
func TestOnlyBigMasterJumpLocks(t *testing.T) {
	master := &fakeSession{key: masterSessionName, vol: 0.5}
	app := &fakeSession{key: "spotify.exe", vol: 0.1}
	m, ui, _ := newTestMap(t, true,
		map[string]*fakeSession{"a": master, "b": app},
		map[int]string{0: masterSessionName, 1: "spotify.exe"})

	settle(m, true)
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.7}) // +20 points
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 1, PercentValue: 1})   // +90 points, app
	settle(m, false)
	if m.isLocked(0) || m.isLocked(1) || ui.get(0) != "" || ui.get(1) != "" {
		t.Fatal("a small master jump or an app slider locked")
	}
	time.Sleep(900 * time.Millisecond)
	if v := master.GetVolume(); v < 0.69 {
		t.Fatalf("master did not ramp to the slider: %v", v)
	}
	if v := app.GetVolume(); v < 0.99 {
		t.Fatalf("app did not ramp to the slider: %v", v)
	}
}

// without the popup the board still must not jump an app to full volume
func TestPlainRampIsNotCutShort(t *testing.T) {
	s := &fakeSession{key: "spotify.exe", vol: 0.2}
	m, _, notifier := newTestMap(t, false, map[string]*fakeSession{"a": s}, map[int]string{0: "spotify.exe"})

	settle(m, true)
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 1})
	settle(m, false)
	time.Sleep(150 * time.Millisecond)

	// noise on the slider while the ramp runs (after the settle window) must not jump
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 0.97})
	if v := s.GetVolume(); v > 0.7 {
		t.Fatalf("a small move cut the ramp short: %v", v)
	}
	time.Sleep(1200 * time.Millisecond)
	if v := s.GetVolume(); v < 0.96 {
		t.Fatalf("ramp did not finish: %v", v)
	}
	if notifier.count != 0 {
		t.Fatal("toast with smoothing on")
	}
}

func TestSmoothingOffWarns(t *testing.T) {
	s := &fakeSession{key: "spotify.exe", vol: 0.2}
	m, _, notifier := newTestMap(t, false, map[string]*fakeSession{"a": s}, map[int]string{0: "spotify.exe"})
	m.deej.config.Automations.SmoothVolume = false
	settle(m, true)
	m.handleSliderMoveEvent(SliderMoveEvent{SliderID: 0, PercentValue: 1})
	if notifier.count != 1 || s.GetVolume() != 1 {
		t.Fatalf("toasts %d, volume %v", notifier.count, s.GetVolume())
	}
}

func TestRampPickupDefaultOn(t *testing.T) {
	if !automationsFromMap(map[string]string{}).RampPickup {
		t.Fatal("ramp_pickup should default to on")
	}
	if automationsFromMap(map[string]string{"ramp_pickup": "false"}).RampPickup {
		t.Fatal("ramp_pickup false was ignored")
	}
}

func TestStepVolumeStartsFromTargetVolume(t *testing.T) {
	s := &fakeSession{key: "spotify.exe", vol: 1.0}
	m, _, _ := newTestMap(t, true, map[string]*fakeSession{"a": s}, map[int]string{0: "spotify.exe", 1: "ghost.exe"})
	sio := m.deej.serial
	sio.currentTargetVolume = m.currentTargetVolume

	events := sio.SubscribeToSliderMoveEvents()
	go func() {
		for range events {
		}
	}()

	// an app at 100% goes to 95%, not to 5%
	sio.StepVolume(0, 5, false)
	if v := sio.keyboardVolumes[0]; v < 0.949 || v > 0.951 {
		t.Fatalf("first step: %v", v)
	}

	// no session at all: start from 100%
	sio.StepVolume(1, 5, false)
	if v := sio.keyboardVolumes[1]; v < 0.949 || v > 0.951 {
		t.Fatalf("no session: %v", v)
	}

	// the system volume as it is now (master at 40%)
	master := &fakeSession{key: "master", vol: 0.4}
	m.add(master)
	m.deej.config.SliderMapping.set(2, []string{"master"})
	sio.StepVolume(2, 10, true)
	if v := sio.keyboardVolumes[2]; v < 0.499 || v > 0.501 {
		t.Fatalf("master: %v", v)
	}

	// a slider set from the settings window keeps its own position
	sio.InjectValue(0, 0.3)
	sio.StepVolume(0, 10, true)
	if v := sio.keyboardVolumes[0]; v < 0.399 || v > 0.401 {
		t.Fatalf("injected: %v", v)
	}
}

func TestFloatNodeIsPlainNumber(t *testing.T) {
	node := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{strNode("ramp_seconds"), floatNode(2), strNode("other"), floatNode(0.5)}}
	out, err := yaml.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Contains(text, "!!float") || !strings.Contains(text, "ramp_seconds: 2.0") || !strings.Contains(text, "other: 0.5") {
		t.Fatalf("yaml: %q", text)
	}
	var back struct {
		Seconds float64 `yaml:"ramp_seconds"`
	}
	if err := yaml.Unmarshal(out, &back); err != nil || back.Seconds != 2 {
		t.Fatalf("parse: %v %v", err, back)
	}
}

func TestMatchNewAppsRespectsLocks(t *testing.T) {
	app := &fakeSession{key: "spotify.exe", vol: 0.2}
	m, _, _ := newTestMap(t, true,
		map[string]*fakeSession{"a": app},
		map[int]string{0: "spotify.exe"})
	setValues := func(v float32) {
		m.deej.serial.stateLock.Lock()
		m.deej.serial.liveValues = []float32{v}
		m.deej.serial.lastLineAt = time.Now()
		m.deej.serial.stateLock.Unlock()
	}
	keys := map[string]bool{"spotify.exe": true}

	// locked slider: the new app keeps its volume
	m.rampLock.Lock()
	m.locks[0] = &sliderLock{timer: time.NewTimer(time.Hour)}
	m.rampLock.Unlock()
	setValues(0.9)
	m.matchSessionsToSliders(keys)
	if got := app.GetVolume(); got != 0.2 {
		t.Fatalf("locked slider changed the new app: %v", got)
	}

	// capped slider: never louder, but quieter is fine
	m.dropLock(0)
	m.rampLock.Lock()
	m.capped[0] = true
	m.rampLock.Unlock()
	m.matchSessionsToSliders(keys)
	if got := app.GetVolume(); got != 0.2 {
		t.Fatalf("capped slider made the new app louder: %v", got)
	}
	setValues(0.1)
	m.matchSessionsToSliders(keys)
	if got := app.GetVolume(); got < 0.08 || got > 0.12 {
		t.Fatalf("capped slider did not make the new app quieter: %v", got)
	}

	// free slider: the new app follows
	m.dropLock(0)
	setValues(0.7)
	m.matchSessionsToSliders(keys)
	if got := app.GetVolume(); got < 0.68 || got > 0.72 {
		t.Fatalf("free slider did not set the new app: %v", got)
	}
}
