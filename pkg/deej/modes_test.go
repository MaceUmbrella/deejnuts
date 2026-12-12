package deej

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func TestZoneFromPosition(t *testing.T) {
	// 3 zones: boundaries at 0.333 and 0.667
	cases := []struct {
		pos  float32
		cur  int
		want int
	}{
		{0.0, -1, 0}, {0.5, -1, 1}, {1.0, -1, 2}, {0.34, -1, 1},
		// from zone 0: needs 3% past the boundary
		{0.34, 0, 0}, {0.35, 0, 0}, {0.37, 0, 1},
		// from zone 1 down: must be 3% below the boundary
		{0.32, 1, 1}, {0.30, 1, 0}, {0.29, 1, 0},
		// from zone 1 up
		{0.68, 1, 1}, {0.70, 1, 2},
		// jump over a zone
		{0.9, 0, 2}, {0.05, 2, 0},
		// edges
		{1.5, 0, 2}, {-0.2, 2, 0},
	}
	for _, c := range cases {
		if got := zoneFromPosition(c.pos, 3, c.cur); got != c.want {
			t.Errorf("pos %v cur %d: got %d want %d", c.pos, c.cur, got, c.want)
		}
	}
	if zoneFromPosition(0.9, 1, -1) != 0 {
		t.Error("one zone is always zone 0")
	}
}

func TestEffectiveVolumeWithLimits(t *testing.T) {
	limits := []ModeLimit{
		{"spotify.exe", 30}, {"deej.browsers", 50}, {"system", 20}, {"master", 40}, {"deej.music", 60},
	}
	cases := []struct {
		key, category string
		volume, want  float32
	}{
		{"spotify.exe", "music", 1.0, 0.3},   // the lowest matching limit wins (app 30 < category 60)
		{"spotify.exe", "music", 0.2, 0.2},   // below the limit: unchanged
		{"Spotify.exe", "music", 0.9, 0.3},   // case does not matter
		{"chrome.exe", "browsers", 0.9, 0.5}, // category
		{"vlc.exe", "music", 0.9, 0.6},       // category
		{"system", "", 1, 0.2},
		{"master", "", 0.8, 0.4},
		{"discord.exe", "voice", 0.9, 0.9}, // no match
		{"notspotify.exe", "", 0.9, 0.9},   // exact names only
	}
	for _, c := range cases {
		if got := applyLimit(limits, c.key, c.category, c.volume); absDiff(got, c.want) > 0.0001 {
			t.Errorf("%s: got %v want %v", c.key, got, c.want)
		}
	}
	if got := applyLimit(nil, "spotify.exe", "music", 0.7); got != 0.7 {
		t.Errorf("no limits changed the volume: %v", got)
	}
	// limit 0 mutes
	if got := applyLimit([]ModeLimit{{"system", 0}}, "system", "", 0.5); got != 0 {
		t.Errorf("limit 0: %v", got)
	}
}

func absDiff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestAutoSwitchDecision(t *testing.T) {
	modes := []Mode{
		{Name: "Gaming", Apps: []string{"eldenring.exe", "Game2.exe"}},
		{Name: "Call", Apps: []string{"zoom.exe"}},
		{Name: "Night"},
	}
	running := map[string]bool{"eldenring.exe": true, "explorer.exe": true}

	cases := []struct {
		name    string
		active  string
		locked  bool
		focused []string
		running map[string]bool
		next    string
		change  bool
	}{
		{"focus a mode app", "Default", false, []string{"EldenRing.exe"}, running, "Gaming", true},
		{"mode app case", "Default", false, []string{"game2.exe"}, running, "Gaming", true},
		{"already active", "Gaming", false, []string{"eldenring.exe"}, running, "Gaming", false},
		{"stays when focus moves away, app runs", "Gaming", false, []string{"chrome.exe"}, running, "Gaming", false},
		{"ends when the app stopped", "Gaming", false, []string{"chrome.exe"}, map[string]bool{"chrome.exe": true}, "Default", true},
		{"locked: nothing changes", "Night", true, []string{"eldenring.exe"}, running, "Night", false},
		{"locked: no return", "Gaming", true, []string{"chrome.exe"}, map[string]bool{}, "Gaming", false},
		{"last action wins: other mode app", "Gaming", false, []string{"zoom.exe"}, running, "Call", true},
		{"default and no match", "Default", false, []string{"chrome.exe"}, running, "Default", false},
		{"unlocked mode without apps ends", "Night", false, []string{"chrome.exe"}, running, "Default", true},
		{"mode removed", "Gone", false, []string{"chrome.exe"}, running, "Default", true},
		{"no focus info", "Gaming", false, nil, running, "Gaming", false},
	}
	for _, c := range cases {
		next, change := autoSwitchDecision(modes, c.active, c.locked, c.focused, c.running)
		if next != c.next || change != c.change {
			t.Errorf("%s: got (%s, %v) want (%s, %v)", c.name, next, change, c.next, c.change)
		}
	}
}

func TestShouldRestore(t *testing.T) {
	if !shouldRestore(0.30, 0.30) || !shouldRestore(0.305, 0.30) || !shouldRestore(0.29, 0.30) {
		t.Error("a volume within 1% of the value we set is restored")
	}
	if shouldRestore(0.35, 0.30) || shouldRestore(0.2, 0.30) {
		t.Error("a volume the user changed is not restored")
	}
}

func sampleModes() []Mode {
	return []Mode{
		{Name: "Gaming", Hotkey: "ctrl+alt+g", Apps: []string{"eldenring.exe", "game2.exe"}, Output: "Headphones (USB Audio)",
			Limits:  []ModeLimit{{"deej.music", 30}, {"system", 20}, {"spotify.exe", 10}},
			Sliders: map[string]ModeSlider{"2": {Targets: []string{"discord.exe", "deej.voice"}, Name: "Chat"}, "3": {Name: "Only a name"}}},
		{Name: "Night mode", Apps: []string{}, Limits: []ModeLimit{{"master", 40}}, Sliders: map[string]ModeSlider{}},
	}
}

func TestModesConfigRoundTrip(t *testing.T) {
	ec := defaultEditableConfig()
	ec.Modes = cleanModes(sampleModes())

	out, err := applyEditableConfig(defaultConfigTemplate, ec)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "name: Gaming") || !strings.Contains(text, "{target: deej.music, max: 30}") {
		t.Fatalf("modes are not written as expected:\n%s", text)
	}

	// read it like deej does
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(strings.NewReader(text)); err != nil {
		t.Fatal(err)
	}
	got := parseModes(v.Get(configKeyModes))
	if !reflect.DeepEqual(got, ec.Modes) {
		t.Fatalf("round trip differs:\n got %#v\nwant %#v", got, ec.Modes)
	}

	// writing again changes nothing
	again, err := applyEditableConfig(out, ec)
	if err != nil || string(again) != text {
		t.Fatalf("second write differs (err %v)", err)
	}

	// no modes: an empty list, which reads back empty
	ec.Modes = []Mode{}
	out, err = applyEditableConfig(out, ec)
	if err != nil || !strings.Contains(string(out), "modes: []") {
		t.Fatalf("empty modes: %v\n%s", err, out)
	}
	v = viper.New()
	v.SetConfigType("yaml")
	_ = v.ReadConfig(strings.NewReader(string(out)))
	if got := parseModes(v.Get(configKeyModes)); len(got) != 0 {
		t.Fatalf("expected no modes, got %v", got)
	}
}

func TestCleanModes(t *testing.T) {
	got := cleanModes([]Mode{
		{Name: "  Gaming  ", Apps: []string{" A.exe", "a.exe", ""}, Limits: []ModeLimit{{"System", 150}, {"system", 5}, {"", 3}}},
		{Name: "gaming"},  // duplicate name
		{Name: "default"}, // reserved
		{Name: ""},
		{Name: "Ok", Sliders: map[string]ModeSlider{"x": {Name: "bad"}, "1": {}, "4": {Targets: []string{"a.exe", "A.exe"}}}},
	})
	if len(got) != 2 || got[0].Name != "Gaming" || got[1].Name != "Ok" {
		t.Fatalf("modes: %#v", got)
	}
	if !reflect.DeepEqual(got[0].Apps, []string{"a.exe"}) {
		t.Errorf("apps: %v", got[0].Apps)
	}
	if !reflect.DeepEqual(got[0].Limits, []ModeLimit{{"system", 100}}) {
		t.Errorf("limits: %v", got[0].Limits)
	}
	if len(got[1].Sliders) != 1 || len(got[1].Sliders["4"].Targets) != 1 {
		t.Errorf("sliders: %v", got[1].Sliders)
	}
}

func TestValidateModes(t *testing.T) {
	base := func() EditableConfig {
		ec := defaultEditableConfig()
		ec.Sliders = [][]string{{"master"}, {"deej.mode"}, {"spotify.exe"}}
		ec.Hotkeys.Pause = "ctrl+shift+alt+p"
		return ec
	}
	cases := []struct {
		name string
		edit func(ec *EditableConfig)
		ok   bool
	}{
		{"valid", func(ec *EditableConfig) { ec.Modes = sampleModes() }, true},
		{"no name", func(ec *EditableConfig) { ec.Modes = []Mode{{Name: " "}} }, false},
		{"name Default", func(ec *EditableConfig) { ec.Modes = []Mode{{Name: "default"}} }, false},
		{"same name", func(ec *EditableConfig) { ec.Modes = []Mode{{Name: "A"}, {Name: "a"}} }, false},
		{"two mode sliders", func(ec *EditableConfig) { ec.Sliders[0] = []string{"deej.mode"} }, false},
		{"hotkey as pause", func(ec *EditableConfig) { ec.Modes = []Mode{{Name: "A", Hotkey: "alt+shift+ctrl+p"}} }, false},
		{"hotkey as other mode", func(ec *EditableConfig) {
			ec.Modes = []Mode{{Name: "A", Hotkey: "ctrl+g"}, {Name: "B", Hotkey: "g+ctrl"}}
		}, false},
		{"hotkey as next mode", func(ec *EditableConfig) {
			ec.Hotkeys.NextMode = "ctrl+alt+right"
			ec.Modes = []Mode{{Name: "A", Hotkey: "alt+ctrl+right"}}
		}, false},
		{"previous mode as next mode", func(ec *EditableConfig) {
			ec.Hotkeys.NextMode = "ctrl+alt+n"
			ec.Hotkeys.PreviousMode = "alt+ctrl+n"
			ec.Modes = []Mode{{Name: "A"}}
		}, false},
		{"previous mode as pause", func(ec *EditableConfig) {
			ec.Hotkeys.PreviousMode = "ctrl+shift+alt+p"
			ec.Modes = []Mode{{Name: "A"}}
		}, false},
		{"hotkey as output", func(ec *EditableConfig) {
			ec.Hotkeys.SwitchOutput = "ctrl+o"
			ec.Modes = []Mode{{Name: "A", Hotkey: "ctrl+o"}}
		}, false},
		{"bad limit target", func(ec *EditableConfig) { ec.Modes = []Mode{{Name: "A", Limits: []ModeLimit{{"deej.nothing", 5}}}} }, false},
		{"empty limit target", func(ec *EditableConfig) { ec.Modes = []Mode{{Name: "A", Limits: []ModeLimit{{"", 5}}}} }, false},
		{"override the mode slider", func(ec *EditableConfig) {
			ec.Modes = []Mode{{Name: "A", Sliders: map[string]ModeSlider{"1": {Targets: []string{"x.exe"}}}}}
		}, false},
		{"mode slider target in a mode", func(ec *EditableConfig) {
			ec.Modes = []Mode{{Name: "A", Sliders: map[string]ModeSlider{"2": {Targets: []string{"deej.mode"}}}}}
		}, false},
		{"name only on the mode slider", func(ec *EditableConfig) {
			ec.Modes = []Mode{{Name: "A", Sliders: map[string]ModeSlider{"1": {Name: "x"}}}}
		}, true},
	}
	for _, c := range cases {
		ec := base()
		c.edit(&ec)
		err := validateModes(&ec)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

// the limit of the active mode caps what a slider (or a restore) sets, and a slider override
// changes the targets
func TestSessionMapUsesActiveMode(t *testing.T) {
	spotify := &fakeSession{key: "spotify.exe", vol: 0.9}
	chrome := &fakeSession{key: "chrome.exe", vol: 0.9}
	m, _, _ := newTestMap(t, false, map[string]*fakeSession{"spotify.exe": spotify, "chrome.exe": chrome}, map[int]string{0: "spotify.exe"})
	mm := &modeManager{d: m.deej, active: "Gaming", sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{}}
	m.deej.modes = mm
	m.deej.config.Modes = []Mode{{Name: "Gaming", Limits: []ModeLimit{{"spotify.exe", 30}},
		Sliders: map[string]ModeSlider{"0": {Targets: []string{"chrome.exe"}, Name: "Web"}}}}

	if err := m.setVolume(spotify, 1.0, false); err != nil || absDiff(spotify.GetVolume(), 0.3) > 0.0001 {
		t.Fatalf("limit not applied: %v %v", err, spotify.GetVolume())
	}
	if targets, _ := m.targetsFor(0); len(targets) != 1 || targets[0] != "chrome.exe" {
		t.Fatalf("override not used: %v", targets)
	}
	if mm.nameFor(0) != "Web" {
		t.Fatal("name override missing")
	}
	mm.active = defaultModeName
	if targets, _ := m.targetsFor(0); targets[0] != "spotify.exe" {
		t.Fatalf("Default must use the normal mapping: %v", targets)
	}
	if err := m.setVolume(spotify, 1.0, false); err != nil || spotify.GetVolume() != 1.0 {
		t.Fatalf("Default has no limits: %v", spotify.GetVolume())
	}
}

func TestDismissedModeStaysOffUntilAppsStop(t *testing.T) {
	modes := []Mode{{Name: "Gaming", Apps: []string{"game.exe"}}}
	running := map[string]bool{"game.exe": true}

	// the user selects Default while the game runs: Gaming must not switch on again
	dismissed := dismissRunning(modes, running, []string{"game.exe"})
	dismissed = keepDismissed(modes, dismissed, running)
	if next, change := autoSwitchDecision(withoutDismissed(modes, dismissed), defaultModeName, false, []string{"game.exe"}, running); change {
		t.Fatalf("dismissed mode switched on: %s", next)
	}

	// the game stops: the mode can switch on again next time
	dismissed = keepDismissed(modes, dismissed, map[string]bool{})
	if len(dismissed) != 0 {
		t.Fatalf("dismissed not cleared: %v", dismissed)
	}
	if next, change := autoSwitchDecision(withoutDismissed(modes, dismissed), defaultModeName, false, []string{"game.exe"}, running); !change || next != "Gaming" {
		t.Fatalf("mode did not switch on again: %s %v", next, change)
	}
}

// an automatic switch must not override a manual lock that came in after the decision
func TestAutoActivateKeepsLock(t *testing.T) {
	m, _, _ := newTestMap(t, false, map[string]*fakeSession{}, map[int]string{})
	m.deej.config.Modes = []Mode{{Name: "Gaming"}}
	mm := &modeManager{d: m.deej, active: "Gaming", locked: true, sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{}}
	if err := mm.Activate(defaultModeName, false); err != nil {
		t.Fatal(err)
	}
	if a, l := mm.State(); a != "Gaming" || !l {
		t.Fatalf("lock was overridden: %s %v", a, l)
	}
}

// two sessions of one app keep separate original volumes
func TestRememberedPerSession(t *testing.T) {
	a := &fakeSession{key: "chrome.exe", vol: 0.3}
	b := &fakeSession{key: "chrome.exe", vol: 0.3}
	m, _, _ := newTestMap(t, false, map[string]*fakeSession{}, map[int]string{})
	m.m["chrome.exe"] = []Session{a, b}
	mm := &modeManager{d: m.deej, active: defaultModeName, sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{
		{"chrome.exe", 0}: {orig: 0.9, set: 0.3},
		{"chrome.exe", 1}: {orig: 0.5, set: 0.3},
	}}
	m.deej.modes = mm
	m.deej.sessions = m
	m.deej.config.Automations.RampSeconds = 0.5
	mm.restoreRemembered()
	// the restore ramps up gently: wait for it
	for i := 0; i < 40 && (absDiff(a.GetVolume(), 0.9) > 0.0001 || absDiff(b.GetVolume(), 0.5) > 0.0001); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if absDiff(a.GetVolume(), 0.9) > 0.0001 || absDiff(b.GetVolume(), 0.5) > 0.0001 {
		t.Fatalf("restore mixed sessions: %v %v", a.GetVolume(), b.GetVolume())
	}
}

// a test mode manager with modes A and B. the mode state file goes to a temporary folder
func newCycleTestManager(t *testing.T, active string) *modeManager {
	t.Helper()
	old, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })

	m, _, _ := newTestMap(t, false, map[string]*fakeSession{}, map[int]string{0: "deej.mode"})
	m.deej.config.Modes = []Mode{{Name: "A"}, {Name: "B"}}
	mm := &modeManager{d: m.deej, active: active, sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{}}
	m.deej.modes = mm
	return mm
}

// the slider top is Default, so a position of 0.9 is zone 0 and 0.1 is the last mode
func TestModeSliderFollowsPositionAtConnect(t *testing.T) {
	mm := newCycleTestManager(t, defaultModeName)

	// a reload (no connect) never changes the mode
	mm.HandleSliderPosition(0.1, true)
	if a, _ := mm.State(); a != defaultModeName {
		t.Fatalf("reload changed the mode to %s", a)
	}

	// a connect does, once
	mm.armConnectApply()
	mm.HandleSliderPosition(0.1, true)
	if a, locked := mm.State(); a != "B" || !locked {
		t.Fatalf("connect: mode = %s locked = %v, want B locked", a, locked)
	}
	mm.HandleSliderPosition(0.9, true) // a later reload reading: no change
	if a, _ := mm.State(); a != "B" {
		t.Fatalf("second reading changed the mode to %s", a)
	}

	// a connect with the slider at the top gives Default (and unlocks)
	mm.armConnectApply()
	mm.HandleSliderPosition(0.95, true)
	if a, locked := mm.State(); a != defaultModeName || locked {
		t.Fatalf("connect at top: %s %v", a, locked)
	}

	// the slider is in the zone of the active mode: nothing changes
	mm.armConnectApply()
	mm.HandleSliderPosition(0.95, true)
	if a, _ := mm.State(); a != defaultModeName {
		t.Fatalf("same zone changed the mode to %s", a)
	}
}

func TestCycleIndex(t *testing.T) {
	cases := []struct {
		cur, n  int
		forward bool
		want    int
	}{{0, 3, true, 1}, {2, 3, true, 0}, {0, 3, false, 2}, {1, 3, false, 0}, {5, 3, true, 1}, {0, 1, true, 0}, {0, 0, true, 0}}
	for _, c := range cases {
		if got := cycleIndex(c.cur, c.n, c.forward); got != c.want {
			t.Errorf("cycleIndex(%d,%d,%v) = %d, want %d", c.cur, c.n, c.forward, got, c.want)
		}
	}
}

func TestCycleModesWraps(t *testing.T) {
	mm := newCycleTestManager(t, defaultModeName)
	want := []string{"A", "B", defaultModeName, "A"}
	for _, w := range want {
		mm.Cycle(true)
		if a, _ := mm.State(); a != w {
			t.Fatalf("next: got %s, want %s", a, w)
		}
	}
	mm.Cycle(false)
	if a, _ := mm.State(); a != defaultModeName {
		t.Fatalf("previous: got %s", a)
	}
	mm.Cycle(false)
	if a, _ := mm.State(); a != "B" {
		t.Fatalf("previous wrap: got %s", a)
	}
}

// the slider keys step through the modes zone by zone when a slider is the mode selector
func TestStepVolumeStepsModes(t *testing.T) {
	mm := newCycleTestManager(t, defaultModeName)
	sio := mm.d.serial
	sio.StepVolume(0, 5, false)
	if a, _ := mm.State(); a != "A" {
		t.Fatalf("down: got %s, want A", a)
	}
	sio.StepVolume(0, 5, false)
	sio.StepVolume(0, 5, false) // at the end: stays
	if a, _ := mm.State(); a != "B" {
		t.Fatalf("down: got %s, want B", a)
	}
	sio.StepVolume(0, 5, true)
	if a, _ := mm.State(); a != "A" {
		t.Fatalf("up: got %s, want A", a)
	}
	sio.StepVolume(0, 5, true)
	sio.StepVolume(0, 5, true) // at the top: stays
	if a, _ := mm.State(); a != defaultModeName {
		t.Fatalf("up: got %s, want Default", a)
	}
}

func TestModeSliderEndZonesShorter(t *testing.T) {
	// 4 zones: the ends cover 18.75% of the readings each, the middle zones 31.25%
	cases := []struct {
		reading float32
		want    int
	}{
		{1, 0}, {0.82, 0}, {0.80, 1}, {0.51, 1}, {0.49, 2}, {0.20, 2}, {0.18, 3}, {0, 3},
	}
	for _, c := range cases {
		if got := zoneFromPosition(modeSliderPos(c.reading, 10, 4), 4, -1); got != c.want {
			t.Errorf("reading %.2f: zone %d, want %d", c.reading, got, c.want)
		}
	}

	// 25%, 3 zones: the ends cover 16.7% of the readings each, the middle zone 66.7%
	cases25 := []struct {
		reading float32
		want    int
	}{
		{1, 0}, {0.85, 0}, {0.82, 1}, {0.51, 1}, {0.18, 1}, {0.15, 2}, {0, 2},
	}
	for _, c := range cases25 {
		if got := zoneFromPosition(modeSliderPos(c.reading, 25, 3), 3, -1); got != c.want {
			t.Errorf("25%%: reading %.2f: zone %d, want %d", c.reading, got, c.want)
		}
	}
}

func TestModeSliderEndsNeverHideEndZones(t *testing.T) {
	// 35% with 4 zones would hide the end zones: the cap keeps both ends reachable
	if z := zoneFromPosition(modeSliderPos(1, 35, 4), 4, -1); z != 0 {
		t.Errorf("top reading: zone %d, want 0", z)
	}
	if z := zoneFromPosition(modeSliderPos(0, 35, 4), 4, -1); z != 3 {
		t.Errorf("bottom reading: zone %d, want 3", z)
	}
}

func TestRememberedVolumesRoundtrip(t *testing.T) {
	m := map[rememberKey]*rememberedVolume{
		{"spotify.exe", 0}: {orig: 0.8, set: 0.3},
		{"spotify.exe", 1}: {orig: 0.6, set: 0.3},
	}
	text := rememberedJSON(m)
	got := parseRemembered([]byte(text))
	if len(got) != 2 || got[rememberKey{"spotify.exe", 1}].orig != 0.6 || got[rememberKey{"spotify.exe", 0}].set != 0.3 {
		t.Fatalf("roundtrip lost data: %v", got)
	}
	if rememberedJSON(nil) != "" || len(parseRemembered([]byte("not json"))) != 0 {
		t.Fatal("empty and bad input must give nothing")
	}
}

func TestSaveRememberedWritesAndDeletesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mode_remembered.json")
	mm := &modeManager{active: defaultModeName, remembered: map[rememberKey]*rememberedVolume{}, rememberedFile: file}
	mm.remembered[rememberKey{"a.exe", 0}] = &rememberedVolume{orig: 0.9, set: 0.2}
	mm.saveRemembered()
	raw, err := os.ReadFile(file)
	if err != nil || len(parseRemembered(raw)) != 1 {
		t.Fatalf("file not written: %v", err)
	}
	mm.remembered = map[rememberKey]*rememberedVolume{}
	mm.saveRemembered()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("file must go when nothing is remembered")
	}
}

func TestPopupTitlePriority(t *testing.T) {
	m, _, _ := newTestMap(t, false, map[string]*fakeSession{}, map[int]string{0: "spotify.exe"})
	d := m.deej
	d.config.SliderOptions = map[int]SliderOption{0: {Name: "Music"}}
	d.config.Modes = []Mode{{Name: "Gaming", Sliders: map[string]ModeSlider{"0": {Name: "Web"}}}}
	mm := &modeManager{d: d, active: "Gaming", sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{}}
	d.modes = mm
	if got := d.popupTitle(0); got != "Web" {
		t.Fatalf("mode name must beat the config name, got %q", got)
	}
	d.config.SliderOptions[0] = SliderOption{Name: "Music", ShortName: "G"}
	if got := d.popupTitle(0); got != "G" {
		t.Fatalf("short name must win, got %q", got)
	}
	mm.active = defaultModeName
	d.config.SliderOptions[0] = SliderOption{Name: "Music"}
	if got := d.popupTitle(0); got != "Music" {
		t.Fatalf("Default uses the config name, got %q", got)
	}
}
