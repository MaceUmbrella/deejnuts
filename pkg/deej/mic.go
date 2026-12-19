package deej

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// micTargetPrefix starts a slider target for one microphone, e.g. "mic:usb headset". the rest is
// part of the capture device's friendly name (case does not matter). plain "mic" stays the default
// capture device
const micTargetPrefix = "mic:"

// InputDevice is an active capture device (microphone)
type InputDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// micSessionKey is the session key of a capture device: "mic:" and its lower case friendly name
func micSessionKey(friendlyName string) string {
	return micTargetPrefix + strings.ToLower(strings.TrimSpace(friendlyName))
}

// micKeyInput is one capture device when keys are made
type micKeyInput struct {
	ID   string // endpoint id: gives a stable order
	Name string // friendly name
}

// assignMicKeys gives each microphone its own session key, in the order of the input. The first
// device (in endpoint id order) of a friendly name keeps "mic:<name>"; the next ones with the same
// name get "mic:<name> (2)", "(3)"... So a key stays the same while the devices stay the same.
func assignMicKeys(devices []micKeyInput) []string {
	order := make([]int, len(devices))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return devices[order[a]].ID < devices[order[b]].ID })
	keys := make([]string, len(devices))
	used := map[string]bool{}
	count := map[string]int{}
	for _, i := range order {
		base := micSessionKey(devices[i].Name)
		key := base
		for n := count[base]; used[key]; {
			n++
			count[base] = n
			key = base + " (" + strconv.Itoa(n+1) + ")"
		}
		used[key] = true
		keys[i] = key
	}
	return keys
}

// isMicTarget tells if a target (or session key) names one microphone ("mic:<name>")
func isMicTarget(target string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(target)), micTargetPrefix)
}

// matchMicKeys returns the session keys that a "mic:<name>" target selects: every key that starts
// with "mic:" and has the text after the colon in it. an empty text selects nothing
func matchMicKeys(target string, keys []string) []string {
	target = strings.ToLower(strings.TrimSpace(target))
	if !strings.HasPrefix(target, micTargetPrefix) {
		return nil
	}
	want := strings.TrimSpace(strings.TrimPrefix(target, micTargetPrefix))
	if want == "" {
		return nil
	}
	out := []string{}
	for _, key := range keys {
		if strings.HasPrefix(key, micTargetPrefix) && strings.Contains(key[len(micTargetPrefix):], want) {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

// resolveMicTarget expands a "mic:<name>" target to the keys of the microphones in the map. when
// none matches, the target itself comes back (so callers always have one element)
func (m *sessionMap) resolveMicTarget(target string) []string {
	m.lock.Lock()
	keys := make([]string, 0, len(m.m))
	for key := range m.m {
		keys = append(keys, key)
	}
	m.lock.Unlock()
	if found := matchMicKeys(target, keys); len(found) > 0 {
		return found
	}
	return []string{target}
}

// micMuteLabel is the text of the tray row
func micMuteLabel(muted bool) string {
	if muted {
		return "Unmute the microphone"
	}
	return "Mute the microphone"
}

var micMuteLock sync.Mutex

// ToggleMicMute mutes or unmutes the default microphone and says so. it returns the new state
func (d *Deej) ToggleMicMute() (bool, error) {
	micMuteLock.Lock()
	defer micMuteLock.Unlock()

	// push-to-talk or push-to-mute is on: the toggle changes the resting state
	if d.micPush.Active() {
		rest, err := d.micPush.ToggleRest()
		if err != nil {
			d.logger.Warnw("Could not change the microphone mute state", "error", err)
			return rest, fmt.Errorf("Windows did not accept the change.")
		}
		if rest {
			d.notifier.Notify("Microphone muted", "Apps hear you only while you hold the push key.")
		} else {
			d.notifier.Notify("Microphone on", "Apps hear you until you hold the push key.")
		}
		return rest, nil
	}

	muted, err := micMuted()
	if err != nil {
		d.logger.Warnw("Could not read the microphone mute state", "error", err)
		return false, fmt.Errorf("Windows did not give the microphone state.")
	}
	if err := setMicMuted(!muted); err != nil {
		d.logger.Warnw("Could not change the microphone mute state", "error", err)
		return muted, fmt.Errorf("Windows did not accept the change.")
	}
	muted = !muted
	d.logger.Infow("Microphone mute changed", "muted", muted)
	if muted {
		d.notifier.Notify("Microphone muted", "Apps do not hear you now.")
	} else {
		d.notifier.Notify("Microphone on", "Apps hear you again.")
	}
	return muted, nil
}

type inputsResponse struct {
	Supported bool          `json:"supported"`
	Muted     bool          `json:"muted"`
	Devices   []InputDevice `json:"devices"`
}

// GET /api/inputs
func (s *settingsServer) handleInputs(r *http.Request) (interface{}, error) {
	resp := inputsResponse{Supported: micSupported, Devices: []InputDevice{}}
	if !micSupported {
		return resp, nil
	}
	devices, err := listInputs()
	if err != nil {
		s.logger.Debugw("Could not list microphones", "error", err)
		return resp, nil
	}
	resp.Devices = devices
	if muted, err := micMuted(); err == nil {
		resp.Muted = muted
	}
	return resp, nil
}
