package deej

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	ps "github.com/mitchellh/go-ps"

	"github.com/omriharel/deej/pkg/deej/util"
)

// Modes (1.6.0): named sets of changes on top of the normal slider setup. The normal setup is the
// built-in mode "Default". A mode can change what sliders control, limit the volume of apps,
// switch on when an app is in focus, switch the sound output and have a shortcut.

const (
	configKeyModes  = "modes"
	defaultModeName = "Default"
	maxModes        = 40 // hotkey ids 10..49
	maxModeName     = 32

	// the slider target that makes a slider choose the mode
	modeSliderTarget = specialTargetTransformPrefix + "mode"

	// a new zone of the mode slider counts only when the position is this far past the boundary
	zoneHysteresis = 0.03

	// a remembered volume is restored only when the app is still within this of what we set
	restoreTolerance = 0.0101

	// overlay row for the "Mode: name" message
	modeOverlayRow = -100

	autoSwitchPoll     = time.Second
	autoSwitchIdlePoll = 4 * time.Second
	runningRefreshGap  = 5 * time.Second
)

var modeStateFile = filepath.Join(logDirectory, "mode_state.json")

// modeRememberedFile keeps the volumes that a mode lowered, so a restart does not lose them
var modeRememberedFile = filepath.Join(logDirectory, "mode_remembered.json")

// ModeLimit caps the volume of the apps it matches
type ModeLimit struct {
	Target string `json:"target"` // app exe name, deej.<category>, system or master
	Max    int    `json:"max"`    // percent, 0-100
}

// ModeSlider changes one slider while the mode is active
type ModeSlider struct {
	Targets []string `json:"targets"`
	Name    string   `json:"name"`
}

// Mode is one named set of changes
type Mode struct {
	Name    string                `json:"name"`
	Hotkey  string                `json:"hotkey"`
	Apps    []string              `json:"apps"`   // switch on when one of these is in focus
	Output  string                `json:"output"` // playback device (friendly name), empty = no change
	Limits  []ModeLimit           `json:"limits"`
	Sliders map[string]ModeSlider `json:"sliders"` // by slider index
}

// ---------- parsing and cleaning ----------

func asMap(v interface{}) map[string]interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		return t
	case map[interface{}]interface{}:
		out := make(map[string]interface{}, len(t))
		for k, val := range t {
			out[fmt.Sprint(k)] = val
		}
		return out
	}
	return nil
}

func asStringList(v interface{}) []string {
	out := []string{}
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) != "" {
			out = append(out, t)
		}
	case []string:
		out = append(out, t...)
	case []interface{}:
		for _, item := range t {
			if s := toString(item); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func asFloat(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

// parseModes reads the "modes" value of the config (a list of maps) into modes
func parseModes(raw interface{}) []Mode {
	modes := []Mode{}
	list, ok := raw.([]interface{})
	if !ok {
		return modes
	}
	for _, item := range list {
		m := asMap(item)
		if m == nil {
			continue
		}
		mode := Mode{
			Name:    toString(m["name"]),
			Hotkey:  toString(m["hotkey"]),
			Output:  toString(m["output"]),
			Apps:    asStringList(m["apps"]),
			Sliders: map[string]ModeSlider{},
		}
		if limits, ok := m["limits"].([]interface{}); ok {
			for _, l := range limits {
				lm := asMap(l)
				if lm == nil {
					continue
				}
				max, ok := asFloat(lm["max"])
				if !ok {
					continue
				}
				mode.Limits = append(mode.Limits, ModeLimit{Target: toString(lm["target"]), Max: int(math.Round(max))})
			}
		}
		for key, val := range asMap(m["sliders"]) {
			sm := asMap(val)
			if sm == nil {
				continue
			}
			mode.Sliders[key] = ModeSlider{Targets: asStringList(sm["targets"]), Name: toString(sm["name"])}
		}
		modes = append(modes, mode)
	}
	return cleanModes(modes)
}

func cleanModeName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > maxModeName {
		name = string(r[:maxModeName])
	}
	return name
}

func cleanLowerList(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range list {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// cleanModes trims and normalizes modes. Modes without a name, named "Default" or with a name
// that was seen before are dropped, and so are bad limits and slider changes. It never returns nil lists
func cleanModes(in []Mode) []Mode {
	out := []Mode{}
	seen := map[string]bool{strings.ToLower(defaultModeName): true}
	for _, m := range in {
		name := cleanModeName(m.Name)
		if name == "" || seen[strings.ToLower(name)] || len(out) >= maxModes {
			continue
		}
		seen[strings.ToLower(name)] = true

		c := Mode{
			Name:    name,
			Hotkey:  strings.ToLower(strings.TrimSpace(m.Hotkey)),
			Output:  strings.TrimSpace(m.Output),
			Apps:    cleanLowerList(m.Apps),
			Limits:  []ModeLimit{},
			Sliders: map[string]ModeSlider{},
		}
		limitSeen := map[string]bool{}
		for _, l := range m.Limits {
			target := strings.ToLower(strings.TrimSpace(l.Target))
			if target == "" || limitSeen[target] {
				continue
			}
			limitSeen[target] = true
			c.Limits = append(c.Limits, ModeLimit{Target: target, Max: clampInt(l.Max, 0, 100)})
		}
		for key, s := range m.Sliders {
			idx, err := strconv.Atoi(strings.TrimSpace(key))
			if err != nil || idx < 0 || idx >= maxSliders {
				continue
			}
			targets := []string{}
			tseen := map[string]bool{}
			for _, t := range s.Targets {
				t = strings.TrimSpace(t)
				if t == "" || tseen[strings.ToLower(t)] {
					continue
				}
				tseen[strings.ToLower(t)] = true
				targets = append(targets, t)
			}
			name := cleanSliderName(s.Name)
			if len(targets) == 0 && name == "" {
				continue
			}
			c.Sliders[strconv.Itoa(idx)] = ModeSlider{Targets: targets, Name: name}
		}
		out = append(out, c)
	}
	return out
}

// ---------- validation ----------

func hotkeyKey(s string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "+")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	sort.Strings(parts)
	return strings.Join(parts, "+")
}

func validLimitTarget(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	switch {
	case t == "":
		return false
	case t == systemSessionName || t == masterSessionName:
		return true
	case strings.HasPrefix(t, specialTargetTransformPrefix):
		return isCategory(strings.TrimPrefix(t, specialTargetTransformPrefix))
	}
	return true
}

func hasModeTarget(targets []string) bool {
	for _, t := range targets {
		if strings.EqualFold(strings.TrimSpace(t), modeSliderTarget) {
			return true
		}
	}
	return false
}

// validateModes checks the modes from the settings window and cleans them
func validateModes(ec *EditableConfig) error {
	modeSliders := 0
	for _, targets := range ec.Sliders {
		if hasModeTarget(targets) {
			modeSliders++
		}
	}
	if modeSliders > 1 {
		return fmt.Errorf("Only one slider can be the mode selector.")
	}

	if len(ec.Modes) > maxModes {
		return fmt.Errorf("There can be at most %d modes.", maxModes)
	}

	names := map[string]bool{strings.ToLower(defaultModeName): true}
	keys := map[string]string{}
	if k := hotkeyKey(ec.Hotkeys.Pause); k != "" {
		keys[k] = "the pause shortcut"
	}
	if k := hotkeyKey(ec.Hotkeys.SwitchOutput); k != "" {
		keys[k] = "the sound output shortcut"
	}
	if k := hotkeyKey(ec.Hotkeys.MicMute); k != "" {
		keys[k] = "the microphone shortcut"
	}
	for _, g := range []struct{ shortcut, label string }{
		{ec.Hotkeys.MicPush, "the microphone push key"}, {ec.Hotkeys.AddFocused, "the add app shortcut"},
		{ec.Hotkeys.NextMode, "the next mode shortcut"}, {ec.Hotkeys.PreviousMode, "the previous mode shortcut"},
	} {
		k := hotkeyKey(g.shortcut)
		if k == "" {
			continue
		}
		if other, dup := keys[k]; dup {
			return fmt.Errorf("%s is the same as %s. Use a different shortcut.", capitalFirst(g.label), other)
		}
		keys[k] = g.label
	}

	for _, m := range ec.Modes {
		name := cleanModeName(m.Name)
		if name == "" {
			return fmt.Errorf("Give each mode a name.")
		}
		if names[strings.ToLower(name)] {
			if strings.EqualFold(name, defaultModeName) {
				return fmt.Errorf("The name Default is not available. Use a different name.")
			}
			return fmt.Errorf("Two modes have the name %q. Give each mode its own name.", name)
		}
		names[strings.ToLower(name)] = true

		if hk := strings.TrimSpace(m.Hotkey); hk != "" {
			if !validHotkey(hk) {
				return fmt.Errorf("The shortcut for the mode %q is not valid. Use modifier keys and one key, for example ctrl+shift+g.", name)
			}
			if other, dup := keys[hotkeyKey(hk)]; dup {
				return fmt.Errorf("The shortcut for the mode %q is the same as %s. Use a different shortcut.", name, other)
			}
			keys[hotkeyKey(hk)] = fmt.Sprintf("the shortcut of another mode (%s)", name)
		}
		for _, l := range m.Limits {
			if !validLimitTarget(l.Target) {
				return fmt.Errorf("A volume limit in the mode %q has no valid app. Select an app or a group.", name)
			}
		}
		for key, s := range m.Sliders {
			idx, err := strconv.Atoi(strings.TrimSpace(key))
			if err != nil || idx < 0 || idx >= maxSliders {
				return fmt.Errorf("The mode %q changes a slider that does not exist.", name)
			}
			if hasModeTarget(s.Targets) {
				return fmt.Errorf("The mode %q cannot make a slider the mode selector.", name)
			}
			if idx < len(ec.Sliders) && hasModeTarget(ec.Sliders[idx]) && len(s.Targets) > 0 {
				return fmt.Errorf("The mode %q changes the mode selector slider. Select a different slider.", name)
			}
		}
	}

	ec.Modes = cleanModes(ec.Modes)
	return nil
}

// ---------- pure logic ----------

// zoneFromPosition gives the zone (0..zones-1) of a slider position (0..1). cur is the zone the
// slider is in now (-1 if unknown): a neighbour zone counts only when the position is
// zoneHysteresis past the boundary, so a slider on a boundary does not flicker
func zoneFromPosition(pos float32, zones int, cur int) int {
	if zones <= 1 {
		return 0
	}
	p := float64(pos)
	z := int(math.Floor(p * float64(zones)))
	if z < 0 {
		z = 0
	}
	if z > zones-1 {
		z = zones - 1
	}
	if cur < 0 || cur >= zones {
		return z
	}
	w := 1 / float64(zones)
	const eps = 1e-6
	for z > cur && p < float64(z)*w+zoneHysteresis-eps {
		z--
	}
	for z < cur && p > float64(z+1)*w-zoneHysteresis+eps {
		z++
	}
	return z
}

// limitMax gives the lowest limit (0..1) that matches a session, or false when none matches.
// key is the lowercase session name, category its category (games, music...) or ""
func limitMax(limits []ModeLimit, key, category string) (float32, bool) {
	best := float32(2)
	found := false
	key = strings.ToLower(key)
	for _, l := range limits {
		target := strings.ToLower(strings.TrimSpace(l.Target))
		match := false
		switch {
		case strings.HasPrefix(target, specialTargetTransformPrefix):
			match = category != "" && strings.TrimPrefix(target, specialTargetTransformPrefix) == category
		default:
			match = target == key
		}
		if !match {
			continue
		}
		v := float32(clampInt(l.Max, 0, 100)) / 100
		if v < best {
			best = v
		}
		found = true
	}
	return best, found
}

// applyLimit gives the effective volume: the lower of the volume and the limit that matches
func applyLimit(limits []ModeLimit, key, category string, volume float32) float32 {
	if max, ok := limitMax(limits, key, category); ok && volume > max {
		return max
	}
	return volume
}

// shouldRestore tells if a remembered volume is put back: only when the user did not change the
// volume since we set it (within 1%)
func shouldRestore(current, set float32) bool {
	return math.Abs(float64(current-set)) <= restoreTolerance
}

// autoSwitchDecision picks the mode for the app in focus. focused are the process names of the
// foreground window, running the lowercase names of all running processes. When the user picked
// a mode (locked) nothing changes. A mode that was switched on stays on while focus moves on to
// other apps, until none of its apps run. It returns the name of the next mode and whether to switch
func autoSwitchDecision(modes []Mode, active string, locked bool, focused []string, running map[string]bool) (string, bool) {
	if locked {
		return active, false
	}
	focus := map[string]bool{}
	for _, f := range focused {
		focus[strings.ToLower(strings.TrimSpace(f))] = true
	}
	matches := func(m Mode) bool {
		for _, a := range m.Apps {
			if focus[strings.ToLower(a)] {
				return true
			}
		}
		return false
	}

	// the active mode keeps priority while one of its apps is in focus
	for _, m := range modes {
		if strings.EqualFold(m.Name, active) && matches(m) {
			return active, false
		}
	}
	for _, m := range modes {
		if matches(m) {
			return m.Name, true
		}
	}

	if strings.EqualFold(active, defaultModeName) || active == "" {
		return defaultModeName, false
	}
	for _, m := range modes {
		if !strings.EqualFold(m.Name, active) {
			continue
		}
		for _, a := range m.Apps {
			if running[strings.ToLower(a)] {
				return active, false
			}
		}
		return defaultModeName, true
	}
	// the active mode is gone
	return defaultModeName, true
}

// sliderPosition is a raw reading (0..1) after dead zone and invert, before the curve. The mode
// slider uses it to find its zone
func (cc *CanonicalConfig) sliderPosition(position float32) float32 {
	v := float64(position)
	if dz := cc.SliderDeadzone; dz > 0 {
		d := float64(dz) / 100
		v = math.Max(0, math.Min(1, (v-d)/(1-2*d)))
	}
	if cc.InvertSliders {
		v = 1 - v
	}
	return float32(v)
}

// ---------- templates ----------

type modeTemplate struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Limits      []ModeLimit `json:"limits"`
}

func modeTemplates() []modeTemplate {
	return []modeTemplate{
		{"blank", "New mode", "Start with nothing. Add your own changes.", []ModeLimit{}},
		{"focus", "Focus", "Keep chat and system sounds low while you work.", []ModeLimit{
			{"system", 10}, {"discord.exe", 20}, {"teams.exe", 20}, {"ms-teams.exe", 20}, {"slack.exe", 20}, {"deej.browsers", 40}}},
		{"gaming", "Gaming", "Keep music and system sounds low while you play.", []ModeLimit{{"deej.music", 30}, {"system", 20}}},
		{"call", "Call", "Keep games, music and browsers low during a call.", []ModeLimit{
			{"deej.music", 15}, {"deej.games", 30}, {"deej.browsers", 30}, {"system", 10}}},
		{"night", "Night", "Keep all sound low so you do not wake other people.", []ModeLimit{{"master", 40}, {"system", 5}}},
		{"movie", "Movie", "Keep system sounds and voice chat low during a film.", []ModeLimit{{"system", 10}, {"deej.voice", 20}}},
		{"stream", "Stream", "Keep music low and system sounds off while you stream.", []ModeLimit{{"deej.music", 25}, {"system", 0}}},
	}
}

// ---------- the manager ----------

// rememberKey names one session: the app key and its place among the sessions of that app, so two
// sessions of one app each keep their own original volume
type rememberKey struct {
	key string
	idx int
}

type rememberedVolume struct {
	orig float32 // volume before the limit
	set  float32 // volume the limit set
}

type modeManager struct {
	d *Deej

	lock       sync.Mutex
	active     string
	locked     bool
	sliderZone int // zone of the mode slider, -1 = not known yet
	remembered map[rememberKey]*rememberedVolume
	overlayGen int
	running    map[string]bool
	// set when a board connects: the first settled reading of the mode slider picks the mode
	applyOnConnect bool
	// dismissed modes do not switch on by app until none of their apps run (set when the user
	// selects Default by hand while such an app runs). dismissNow asks autoLoop to fill it
	dismissed  map[string]bool
	dismissNow bool
	runningAt  time.Time

	rememberedFile  string // where the remembered volumes go ("" = nowhere)
	rememberedSaved string // text last written, so an unchanged map is not written again

	outputLock    sync.Mutex
	outputChanged bool
	outputBefore  string
}

// rememberedEntry is one remembered volume in the file
type rememberedEntry struct {
	Key  string  `json:"key"`
	Idx  int     `json:"idx"`
	Orig float32 `json:"orig"`
	Set  float32 `json:"set"`
}

// rememberedJSON gives the text for the file, "" when nothing is remembered (entries are sorted)
func rememberedJSON(m map[rememberKey]*rememberedVolume) string {
	if len(m) == 0 {
		return ""
	}
	list := make([]rememberedEntry, 0, len(m))
	for k, r := range m {
		list = append(list, rememberedEntry{k.key, k.idx, r.orig, r.set})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Key != list[j].Key {
			return list[i].Key < list[j].Key
		}
		return list[i].Idx < list[j].Idx
	})
	raw, err := json.Marshal(list)
	if err != nil {
		return ""
	}
	return string(raw)
}

// parseRemembered reads the text of the file
func parseRemembered(raw []byte) map[rememberKey]*rememberedVolume {
	out := map[rememberKey]*rememberedVolume{}
	var list []rememberedEntry
	if json.Unmarshal(raw, &list) != nil {
		return out
	}
	for _, e := range list {
		if e.Key == "" || e.Idx < 0 {
			continue
		}
		out[rememberKey{e.Key, e.Idx}] = &rememberedVolume{orig: e.Orig, set: e.Set}
	}
	return out
}

// saveRemembered writes the remembered volumes when they changed, and deletes the file when
// nothing is remembered. do not call it with mm.lock held
func (mm *modeManager) saveRemembered() {
	if mm.rememberedFile == "" {
		return
	}
	mm.lock.Lock()
	text := rememberedJSON(mm.remembered)
	same := text == mm.rememberedSaved
	mm.rememberedSaved = text
	mm.lock.Unlock()
	if same {
		return
	}
	if text == "" {
		_ = os.Remove(mm.rememberedFile)
		return
	}
	writeLogText(mm.rememberedFile, text)
}

type modeState struct {
	Active string `json:"active"`
	Locked bool   `json:"locked"`
}

func newModeManager(d *Deej) *modeManager {
	mm := &modeManager{d: d, active: defaultModeName, sliderZone: -1, remembered: map[rememberKey]*rememberedVolume{}, rememberedFile: modeRememberedFile}
	if raw, err := os.ReadFile(mm.rememberedFile); err == nil {
		mm.remembered = parseRemembered(raw)
		mm.rememberedSaved = rememberedJSON(mm.remembered)
	}
	if raw, err := os.ReadFile(modeStateFile); err == nil {
		var st modeState
		if json.Unmarshal(raw, &st) == nil && strings.TrimSpace(st.Active) != "" {
			mm.active = strings.TrimSpace(st.Active)
			mm.locked = st.Locked && !strings.EqualFold(mm.active, defaultModeName)
		}
	}
	return mm
}

func (mm *modeManager) save() {
	mm.lock.Lock()
	st := modeState{Active: mm.active, Locked: mm.locked}
	mm.lock.Unlock()
	raw, err := json.Marshal(st)
	if err == nil {
		writeLogText(modeStateFile, string(raw))
	}
}

func (mm *modeManager) configModes() []Mode {
	if mm.d == nil || mm.d.config == nil {
		return nil
	}
	return mm.d.config.Modes
}

// findMode looks a mode up by name (case does not matter)
func (mm *modeManager) findMode(name string) (Mode, bool) {
	for _, m := range mm.configModes() {
		if strings.EqualFold(m.Name, name) {
			return m, true
		}
	}
	return Mode{}, false
}

// sanitizeLocked makes the active mode one that exists. mm.lock must be held. It returns true when it changed the state
func (mm *modeManager) sanitizeLocked() bool {
	if strings.EqualFold(mm.active, defaultModeName) {
		changed := mm.active != defaultModeName || mm.locked
		mm.active, mm.locked = defaultModeName, false
		return changed
	}
	if m, ok := mm.findMode(mm.active); ok {
		mm.active = m.Name
		return false
	}
	mm.active, mm.locked = defaultModeName, false
	return true
}

// State gives the active mode and whether the user locked it
func (mm *modeManager) State() (string, bool) {
	if mm == nil {
		return defaultModeName, false
	}
	mm.lock.Lock()
	changed := mm.sanitizeLocked()
	active, locked := mm.active, mm.locked
	mm.lock.Unlock()
	if changed {
		mm.save()
	}
	return active, locked
}

// activeMode gives the active mode, or false for Default
func (mm *modeManager) activeMode() (Mode, bool) {
	active, _ := mm.State()
	if active == defaultModeName {
		return Mode{}, false
	}
	return mm.findMode(active)
}

func (mm *modeManager) activeLimits() []ModeLimit {
	if mm == nil {
		return nil
	}
	if m, ok := mm.activeMode(); ok {
		return m.Limits
	}
	return nil
}

// limitVolume gives the volume of a session after the limits of the active mode
func (mm *modeManager) limitVolume(key, category string, volume float32) float32 {
	if mm == nil {
		return volume
	}
	return applyLimit(mm.activeLimits(), key, category, volume)
}

// overrideTargets gives the targets the active mode sets for a slider
func (mm *modeManager) overrideTargets(slider int) ([]string, bool) {
	if mm == nil {
		return nil, false
	}
	m, ok := mm.activeMode()
	if !ok {
		return nil, false
	}
	s, ok := m.Sliders[strconv.Itoa(slider)]
	if !ok || len(s.Targets) == 0 {
		return nil, false
	}
	return s.Targets, true
}

// nameFor gives the slider name the active mode sets, or ""
func (mm *modeManager) nameFor(slider int) string {
	if mm == nil {
		return ""
	}
	if m, ok := mm.activeMode(); ok {
		return m.Sliders[strconv.Itoa(slider)].Name
	}
	return ""
}

// ---------- switching ----------

// Activate switches to a mode. manual is true for a pick by the user (it locks the mode, unless
// it is Default, which clears the lock and turns auto-switch on again)
func (mm *modeManager) Activate(name string, manual bool) error {
	name = strings.TrimSpace(name)
	canonical := ""
	if strings.EqualFold(name, defaultModeName) {
		canonical = defaultModeName
	} else if m, ok := mm.findMode(name); ok {
		canonical = m.Name
	} else {
		return fmt.Errorf("There is no mode with that name.")
	}

	mm.lock.Lock()
	if !manual && mm.locked {
		// a manual pick came in after the caller read the state: keep it
		mm.lock.Unlock()
		return nil
	}
	prev, wasLocked := mm.active, mm.locked
	mm.active = canonical
	if manual {
		mm.locked = canonical != defaultModeName
		if canonical == defaultModeName {
			mm.dismissNow = true
		}
	}
	locked := mm.locked
	mm.lock.Unlock()

	changed := !strings.EqualFold(prev, canonical)
	if changed || wasLocked != locked {
		mm.save()
	}
	if !changed {
		return nil
	}

	mm.d.logger.Infow("Mode changed", "from", prev, "to", canonical, "manual", manual)
	mm.afterSwitch(canonical, locked)
	return nil
}

// ActivateIndex switches to the mode at this place in the config list (mode hotkeys)
func (mm *modeManager) ActivateIndex(i int) {
	modes := mm.configModes()
	if i < 0 || i >= len(modes) {
		return
	}
	if err := mm.Activate(modes[i].Name, true); err != nil {
		mm.d.logger.Warnw("Mode shortcut failed", "error", err)
	}
}

// cycleIndex gives the place after (or before) cur in a list of n, going round at the ends
func cycleIndex(cur, n int, forward bool) int {
	if n <= 0 {
		return 0
	}
	if cur < 0 || cur >= n {
		cur = 0
	}
	if forward {
		return (cur + 1) % n
	}
	return (cur + n - 1) % n
}

// activeZone gives the zone of the active mode: 0 = Default, 1.. = place in the mode list
func (mm *modeManager) activeZone(modes []Mode) int {
	active, _ := mm.State()
	for i, m := range modes {
		if strings.EqualFold(m.Name, active) {
			return i + 1
		}
	}
	return 0
}

func zoneName(modes []Mode, zone int) string {
	if zone > 0 && zone <= len(modes) {
		return modes[zone-1].Name
	}
	return defaultModeName
}

// Cycle picks the next (or previous) mode by hand: Default, mode 1 ... the last mode, Default
func (mm *modeManager) Cycle(forward bool) {
	modes := mm.configModes()
	z := cycleIndex(mm.activeZone(modes), len(modes)+1, forward)
	if err := mm.Activate(zoneName(modes, z), true); err != nil {
		mm.d.logger.Warnw("Mode shortcut failed", "error", err)
	}
}

// StepZone moves the mode selector one zone up (towards Default) or down, from the keyboard.
// it stops at the ends
func (mm *modeManager) StepZone(up bool) {
	modes := mm.configModes()
	z := mm.activeZone(modes)
	if up {
		z--
	} else {
		z++
	}
	if z < 0 || z > len(modes) {
		return
	}
	mm.lock.Lock()
	mm.sliderZone = z
	mm.lock.Unlock()
	if err := mm.Activate(zoneName(modes, z), true); err != nil {
		mm.d.logger.Warnw("Mode selector could not switch", "error", err)
	}
}

// armConnectApply makes the next settled reading of the mode slider pick the mode (a connect)
func (mm *modeManager) armConnectApply() {
	mm.lock.Lock()
	mm.applyOnConnect = true
	mm.lock.Unlock()
}

// Unlock lets auto-switch work again
func (mm *modeManager) Unlock() {
	mm.lock.Lock()
	changed := mm.locked
	mm.locked = false
	mm.lock.Unlock()
	if changed {
		mm.save()
	}
}

func (mm *modeManager) afterSwitch(name string, locked bool) {
	d := mm.d
	mm.showOverlay(name, locked)

	mode, isMode := mm.findMode(name)
	go func() {
		defer recoverCrash()
		d.sendBoardBlink(mm.zoneOf(name))
	}()
	go func() {
		defer recoverCrash()
		if isMode {
			mm.applyOutput(&mode)
		} else {
			mm.applyOutput(nil)
		}
	}()

	if d.Paused() || d.sessions == nil {
		return
	}
	d.sessions.reapplyForMode()
	mm.restoreRemembered()
	mm.enforceUnmapped(nil)
}

// EnforceAsync applies the limits to apps that are not on a slider (after a resume)
func (mm *modeManager) EnforceAsync() {
	if mm == nil {
		return
	}
	go func() {
		defer recoverCrash()
		mm.restoreRemembered()
		mm.enforceUnmapped(nil)
	}()
}

// startupApply runs once at start: it puts back volumes that a mode lowered before deej closed,
// and sets the sound output of a mode that was active at the last exit
func (mm *modeManager) startupApply() {
	if !mm.d.Paused() {
		mm.restoreRemembered()
	}
	if mode, ok := mm.activeMode(); ok && strings.TrimSpace(mode.Output) != "" {
		mm.applyOutput(&mode)
	}
}

func (mm *modeManager) showOverlay(name string, locked bool) {
	d := mm.d
	if d.overlay == nil || !d.config.Automations.VolumeOverlay {
		return
	}
	style := d.overlayStyle(d.config.Automations.OverlayPosition)
	// with a mode selector in the popup, the mode is a normal row (it never changes the layout)
	if d.showModeRow(style) {
		d.overlay.Remove(modeOverlayRow)
		if d.config.Automations.OverlayShow == overlayShowAll {
			d.showVolumeRows(style, -1)
		}
		return
	}
	text := "Your normal slider setup"
	if name != defaultModeName {
		text = "Switched by an app"
		if locked {
			text = "Locked. Select Default to unlock."
		}
	}
	mm.lock.Lock()
	mm.overlayGen++
	gen := mm.overlayGen
	mm.lock.Unlock()

	d.overlay.ShowPinned(modeOverlayRow, "Mode: "+name, text, style)
	time.AfterFunc(2*time.Second, func() {
		defer recoverCrash()
		mm.lock.Lock()
		same := mm.overlayGen == gen
		mm.lock.Unlock()
		if same && d.overlay != nil {
			d.overlay.Remove(modeOverlayRow)
		}
	})
}

// applyOutput sets the sound output of a mode, or goes back to the device from before
func (mm *modeManager) applyOutput(mode *Mode) {
	if !outputsSupported {
		return
	}
	mm.outputLock.Lock()
	defer mm.outputLock.Unlock()

	want := ""
	if mode != nil {
		want = strings.TrimSpace(mode.Output)
	}
	if want != "" {
		if !mm.outputChanged {
			devices, currentID, err := listOutputs()
			if err != nil {
				return
			}
			for _, dev := range devices {
				if dev.ID == currentID {
					mm.outputBefore = dev.Name
				}
			}
		}
		if err := mm.d.setOutputOpts(want, false); err != nil {
			mm.d.logger.Debugw("Mode could not set the sound output", "device", want, "error", err)
			return
		}
		mm.outputChanged = true
		return
	}
	if mm.outputChanged {
		before := mm.outputBefore
		mm.outputChanged, mm.outputBefore = false, ""
		if before != "" {
			if err := mm.d.setOutputOpts(before, false); err != nil {
				mm.d.logger.Debugw("Could not go back to the earlier sound output", "device", before, "error", err)
			}
		}
	}
}

// ---------- the mode slider ----------

// modeSliderIndex gives the slider that is the mode selector (in the normal setup), or -1
func (mm *modeManager) modeSliderIndex() int {
	idx := -1
	mm.d.config.SliderMapping.iterate(func(i int, targets []string) {
		if hasModeTarget(targets) {
			idx = i
		}
	})
	return idx
}

// isModeSlider tells if this slider is the mode selector
func (mm *modeManager) isModeSlider(slider int) bool {
	return mm != nil && mm.d.config != nil && mm.d.config.SliderMapping != nil && mm.modeSliderIndex() == slider
}

// HandleSliderPosition takes a reading of the mode slider (0..1, after invert). Readings in the
// settle window after a connect or reload only set where the slider is, so a reconnect never
// changes the mode. Moving into another zone is a manual pick. The top of the slider (1.0) is
// Default and the modes follow downwards in list order, so the zone is taken from 1-pos
// mode_slider_ends: most slider pots reach their end value before the knob reaches the end of its
// travel, so the top and bottom zones felt longer than the others. the zones are measured as if
// the travel went this far past each end of the readings, which makes the end zones shorter

// modeSliderPos turns a slider reading (1 = top) into the position used for the zones (0 = top).
// endsPercent (0-35) is how much of the travel at each end is added
// the edge stays below 80% of one zone, so the top and bottom zones never disappear
func modeSliderPos(pos float32, endsPercent int, zones int) float32 {
	edge := float64(clampInt(endsPercent, 0, 35)) / 100
	if zones > 1 {
		edge = math.Min(edge, 0.8/float64(zones))
	}
	return float32(edge + float64(1-pos)*(1-2*edge))
}

// modeSliderEnds gives the mode_slider_ends setting
func (mm *modeManager) modeSliderEnds() int {
	if mm.d == nil || mm.d.config == nil {
		return defaultModeSliderEnds
	}
	return mm.d.config.ModeSliderEnds
}

func (mm *modeManager) HandleSliderPosition(pos float32, settling bool) {
	modes := mm.configModes()
	zones := len(modes) + 1
	ends := mm.modeSliderEnds()

	mm.lock.Lock()
	if settling || mm.sliderZone < 0 || mm.sliderZone >= zones {
		z := zoneFromPosition(modeSliderPos(pos, ends, zones), zones, -1)
		mm.sliderZone = z
		// after a connect (not a reload) the slider decides the mode
		apply := settling && mm.applyOnConnect
		mm.applyOnConnect = false
		mm.lock.Unlock()
		if apply && z != mm.activeZone(modes) {
			if err := mm.Activate(zoneName(modes, z), true); err != nil {
				mm.d.logger.Warnw("Mode slider could not switch", "error", err)
			}
		}
		return
	}
	z := zoneFromPosition(modeSliderPos(pos, ends, zones), zones, mm.sliderZone)
	if z == mm.sliderZone {
		mm.lock.Unlock()
		return
	}
	mm.sliderZone = z
	mm.lock.Unlock()

	name := defaultModeName
	if z > 0 {
		name = modes[z-1].Name
	}
	if err := mm.Activate(name, true); err != nil {
		mm.d.logger.Warnw("Mode slider could not switch", "error", err)
	}
}

// ---------- limits for apps that are not on a slider ----------

// drivenSessions are the sessions a slider with a reading controls right now
func (m *sessionMap) drivenSessions() map[Session]bool {
	driven := map[Session]bool{}
	values := m.deej.serial.CurrentValues()
	for idx := range values {
		targets, ok := m.targetsFor(idx)
		if !ok || hasModeTarget(targets) {
			continue
		}
		for _, target := range targets {
			for _, resolved := range m.resolveTarget(target) {
				if found, ok := m.get(resolved); ok {
					for _, s := range found {
						driven[s] = true
					}
				}
			}
		}
	}
	return driven
}

func (m *sessionMap) allSessions() []Session {
	m.lock.Lock()
	defer m.lock.Unlock()
	out := []Session{}
	for _, list := range m.m {
		out = append(out, list...)
	}
	return out
}

// enforceUnmapped lowers matched apps that no slider controls to their limit and remembers the
// volume they had. only limits the keys in the set (new sessions) unless it is nil
func (mm *modeManager) enforceUnmapped(only map[string]bool) {
	limits := mm.activeLimits()
	m := mm.d.sessions
	if len(limits) == 0 || m == nil {
		return
	}
	driven := m.drivenSessions()
	seen := map[string]int{}
	for _, s := range m.allSessions() {
		key := s.Key()
		rk := rememberKey{key, seen[key]}
		seen[key]++
		if only != nil && !only[key] {
			continue
		}
		max, ok := limitMax(limits, key, m.categoryOf(key))
		if !ok || driven[s] {
			continue
		}
		cur := s.GetVolume()
		if cur <= max+0.001 {
			continue
		}
		mm.lock.Lock()
		if r, has := mm.remembered[rk]; has {
			r.set = max
		} else {
			mm.remembered[rk] = &rememberedVolume{orig: cur, set: max}
		}
		mm.lock.Unlock()
		mm.saveRemembered()
		mm.d.logger.Debugw("Mode limit lowers an app", "app", key, "from", cur, "to", max)
		if err := m.setVolume(s, max, false); err != nil {
			mm.d.logger.Debugw("Mode limit failed", "app", key, "error", err)
		}
	}
}

// onNewSessions gives apps that just opened the limit of the active mode
func (mm *modeManager) onNewSessions(keys map[string]bool) {
	if mm == nil || len(keys) == 0 || mm.d.Paused() {
		return
	}
	// a volume remembered from before a restart: put it back when its app opens
	mm.lock.Lock()
	pending := false
	for rk := range mm.remembered {
		if keys[rk.key] {
			pending = true
			break
		}
	}
	mm.lock.Unlock()
	if pending {
		go func() {
			defer recoverCrash()
			mm.restoreRemembered()
		}()
	}
	if len(mm.activeLimits()) == 0 {
		return
	}
	go func() {
		defer recoverCrash()
		mm.enforceUnmapped(keys)
	}()
}

// restoreRemembered puts back the volume of apps that the previous mode lowered, unless the new
// mode limits them too or the user changed the volume since. An app that is not open keeps its
// entry: Windows keeps its low volume, so it is put back when the app opens (onNewSessions), also
// after a pause, a resume or a restart
func (mm *modeManager) restoreRemembered() {
	defer mm.saveRemembered()
	m := mm.d.sessions
	if m == nil {
		return
	}
	limits := mm.activeLimits()

	mm.lock.Lock()
	entries := map[rememberKey]rememberedVolume{}
	for k, r := range mm.remembered {
		entries[k] = *r
	}
	mm.lock.Unlock()

	for rk, r := range entries {
		key := rk.key
		all, _ := m.get(key)
		_, stillLimited := limitMax(limits, key, m.categoryOf(key))
		var sessions []Session
		if rk.idx < len(all) {
			sessions = all[rk.idx : rk.idx+1]
		}
		changed := false
		for _, s := range sessions {
			if !shouldRestore(s.GetVolume(), r.set) {
				changed = true
			}
		}
		if stillLimited && !changed {
			continue // the new mode limits it too: keep the first volume
		}
		if len(sessions) == 0 {
			continue
		}
		mm.lock.Lock()
		delete(mm.remembered, rk)
		mm.lock.Unlock()
		if stillLimited {
			continue
		}
		for _, s := range sessions {
			if shouldRestore(s.GetVolume(), r.set) {
				if err := m.setVolume(s, r.orig, true); err != nil {
					mm.d.logger.Debugw("Could not restore app volume", "app", key, "error", err)
				}
			}
		}
	}
}

// reapplyForMode sets every app that a slider controls to its slider's volume under the active
// mode. Louder volumes ramp up (ramp_seconds), quieter ones apply at once. Locked sliders
// (hearing protection) stay as they are
func (m *sessionMap) reapplyForMode() {
	values := m.deej.serial.CurrentValues()
	for idx, v := range values {
		targets, ok := m.targetsFor(idx)
		if !ok || hasModeTarget(targets) || m.isLocked(idx) {
			continue
		}
		m.rampLock.Lock()
		capped := m.capped[idx]
		m.rampLock.Unlock()

		seen := map[Session]bool{}
		for _, target := range targets {
			for _, resolved := range m.resolveTarget(target) {
				found, ok := m.get(resolved)
				if !ok {
					continue
				}
				for _, s := range found {
					if seen[s] {
						continue
					}
					seen[s] = true
					if capped && m.limited(s, v)-s.GetVolume() >= rampThreshold {
						continue
					}
					if err := m.setVolume(s, v, true); err != nil {
						m.logger.Debugw("Could not apply the mode to a session", "error", err)
					}
				}
			}
		}
	}
}

// ---------- slider targets under the active mode ----------

// targetsFor gives the targets of a slider under the active mode
func (m *sessionMap) targetsFor(slider int) ([]string, bool) {
	if t, ok := m.deej.modes.overrideTargets(slider); ok {
		return t, true
	}
	return m.deej.config.SliderMapping.get(slider)
}

// iterateMapping goes over all sliders with their targets under the active mode
func (m *sessionMap) iterateMapping(f func(int, []string)) {
	if m.deej.modes == nil {
		m.deej.config.SliderMapping.iterate(f)
		return
	}
	all := map[int][]string{}
	m.deej.config.SliderMapping.iterate(func(idx int, targets []string) { all[idx] = targets })
	if mode, ok := m.deej.modes.activeMode(); ok {
		for key, s := range mode.Sliders {
			if idx, err := strconv.Atoi(key); err == nil && len(s.Targets) > 0 {
				all[idx] = s.Targets
			}
		}
	}
	for idx, targets := range all {
		f(idx, targets)
	}
}

// limited gives the volume a session gets for a slider volume, after the mode limits
func (m *sessionMap) limited(session Session, v float32) float32 {
	if m.deej.modes == nil {
		return v
	}
	key := session.Key()
	return m.deej.modes.limitVolume(key, m.categoryOf(key), v)
}

// sliderTargets gives the targets of a slider under the active mode
func (d *Deej) sliderTargets(idx int) []string {
	if t, ok := d.modes.overrideTargets(idx); ok {
		return t
	}
	t, _ := d.config.SliderMapping.get(idx)
	return t
}

// ---------- background work ----------

// startModes starts the auto-switch loop and watches config reloads
func (d *Deej) startModes() {
	mm := d.modes
	reload := d.config.SubscribeToChanges()
	go func() {
		defer recoverCrash()
		for range reload {
			mm.onConfigReload()
		}
	}()
	go func() {
		defer recoverCrash()
		mm.autoLoop()
	}()
	go func() {
		defer recoverCrash()
		time.Sleep(2 * time.Second) // the sessions and the sound devices are ready by then
		mm.startupApply()
	}()
}

func (mm *modeManager) onConfigReload() {
	mm.lock.Lock()
	mm.sliderZone = -1
	changed := mm.sanitizeLocked()
	mm.lock.Unlock()
	if changed {
		mm.save()
	}
	// the sessions are read again after a reload: then give the limits to the apps that no slider controls
	go func() {
		defer recoverCrash()
		time.Sleep(1500 * time.Millisecond)
		if !mm.d.Paused() {
			mm.enforceUnmapped(nil)
		}
	}()
}

// runningProcesses gives the lowercase names of the running processes, at most every 5 seconds
func (mm *modeManager) runningProcesses() map[string]bool {
	if mm.running != nil && time.Since(mm.runningAt) < runningRefreshGap {
		return mm.running
	}
	procs, err := ps.Processes()
	if err != nil {
		return mm.running
	}
	set := make(map[string]bool, len(procs))
	for _, p := range procs {
		set[strings.ToLower(p.Executable())] = true
	}
	mm.running, mm.runningAt = set, time.Now()
	return set
}

// autoIdlePoll is the wait after a pass that did nothing. when no mode has apps and the default
// mode is active, nothing can switch on, so the loop only needs to notice a config change
func autoIdlePoll(usesApps bool, active string) time.Duration {
	if !usesApps && active == defaultModeName {
		return autoSwitchIdlePoll
	}
	return autoSwitchPoll
}

// autoNextDelay is the wait after a pass that did nothing. while deej is paused or the mode is
// locked, nothing can switch, so the loop only needs to notice a change now and then
func autoNextDelay(paused, locked, usesApps bool, active string) time.Duration {
	if paused || locked {
		return autoSwitchIdlePoll
	}
	return autoIdlePoll(usesApps, active)
}

// autoLoop switches the mode by the app in focus (Windows only). It does nothing while the user
// has locked a mode, and while deej is paused
func (mm *modeManager) autoLoop() {
	if runtime.GOOS != "windows" {
		return
	}
	delay := autoSwitchPoll
	for {
		time.Sleep(delay)
		delay = autoSwitchPoll
		modes := mm.configModes()
		usesApps := false
		for _, m := range modes {
			if len(m.Apps) > 0 {
				usesApps = true
			}
		}
		active, locked := mm.State()
		// without apps in any mode nothing can switch on, but an unlocked mode still ends
		if locked || mm.d.Paused() || (!usesApps && active == defaultModeName) {
			delay = autoNextDelay(mm.d.Paused(), locked, usesApps, active)
			continue
		}
		focused, err := util.GetCurrentWindowProcessNames()
		if err != nil {
			focused = nil
		}
		running := mm.runningProcesses()
		mm.lock.Lock()
		if mm.dismissNow {
			mm.dismissNow = false
			mm.dismissed = dismissRunning(modes, running, focused)
		}
		mm.dismissed = keepDismissed(modes, mm.dismissed, running)
		allowed := withoutDismissed(modes, mm.dismissed)
		mm.lock.Unlock()
		next, change := autoSwitchDecision(allowed, active, locked, focused, running)
		if change {
			if err := mm.Activate(next, false); err != nil {
				mm.d.logger.Debugw("Auto-switch failed", "error", err)
			}
		}
	}
}

// modeRunning tells if one of the mode apps runs or is in focus
func modeRunning(m Mode, running map[string]bool, focused []string) bool {
	for _, a := range m.Apps {
		a = strings.ToLower(a)
		if running[a] {
			return true
		}
		for _, f := range focused {
			if strings.EqualFold(strings.TrimSpace(f), a) {
				return true
			}
		}
	}
	return false
}

// dismissRunning gives the modes with a running app: the user chose Default while they ran
func dismissRunning(modes []Mode, running map[string]bool, focused []string) map[string]bool {
	out := map[string]bool{}
	for _, m := range modes {
		if modeRunning(m, running, focused) {
			out[strings.ToLower(m.Name)] = true
		}
	}
	return out
}

// keepDismissed drops the modes whose apps all stopped (they can switch on again next time)
func keepDismissed(modes []Mode, dismissed, running map[string]bool) map[string]bool {
	if len(dismissed) == 0 {
		return dismissed
	}
	out := map[string]bool{}
	for _, m := range modes {
		if dismissed[strings.ToLower(m.Name)] && modeRunning(m, running, nil) {
			out[strings.ToLower(m.Name)] = true
		}
	}
	return out
}

func withoutDismissed(modes []Mode, dismissed map[string]bool) []Mode {
	if len(dismissed) == 0 {
		return modes
	}
	out := make([]Mode, 0, len(modes))
	for _, m := range modes {
		if !dismissed[strings.ToLower(m.Name)] {
			out = append(out, m)
		}
	}
	return out
}

// ---------- API ----------

type modeSummary struct {
	Name      string      `json:"name"`
	HasHotkey bool        `json:"hasHotkey"`
	Apps      []string    `json:"apps"`
	Limits    []ModeLimit `json:"limits"`
	Output    string      `json:"output"`
}

type modesResponse struct {
	Active    string         `json:"active"`
	Locked    bool           `json:"locked"`
	Modes     []modeSummary  `json:"modes"`
	Templates []modeTemplate `json:"templates"`
}

type modeLive struct {
	Active string `json:"active"`
	Locked bool   `json:"locked"`
}

func (s *settingsServer) modesResponse() modesResponse {
	active, locked := s.deej.modes.State()
	resp := modesResponse{Active: active, Locked: locked, Modes: []modeSummary{}, Templates: modeTemplates()}
	for _, m := range s.deej.config.Modes {
		resp.Modes = append(resp.Modes, modeSummary{
			Name: m.Name, HasHotkey: m.Hotkey != "", Apps: m.Apps, Limits: m.Limits, Output: m.Output,
		})
	}
	return resp
}

// GET /api/modes
func (s *settingsServer) handleModes(r *http.Request) (interface{}, error) {
	return s.modesResponse(), nil
}

// POST /api/modes/activate {"name": "Gaming"}: a pick by the user
func (s *settingsServer) handleModeActivate(r *http.Request) (interface{}, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("read request: %w", err)
	}
	if err := s.deej.modes.Activate(body.Name, true); err != nil {
		return nil, err
	}
	return s.modesResponse(), nil
}

// POST /api/modes/unlock
func (s *settingsServer) handleModeUnlock(r *http.Request) (interface{}, error) {
	s.deej.modes.Unlock()
	return s.modesResponse(), nil
}

func capitalFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
