package deej

import (
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	ps "github.com/mitchellh/go-ps"
)

// per-app sound output (Windows "App volume and device preferences"): config audio_output.app_devices
// maps an exe name to the friendly name of a playback device (substring match, case does not matter)

const (
	// Windows names an endpoint for the policy API like this: prefix, endpoint id, suffix by data flow
	appEndpointPrefix       = `\\?\SWD#MMDEVAPI#`
	appEndpointRenderSuffix = "#{e6327cad-dcec-4949-ae8a-991e976a79d2}"
)

// appEndpointPath is the device id string the audio policy API wants for a playback endpoint id.
// an empty id gives an empty string: that sets the app back to the Windows default
func appEndpointPath(endpointID string) string {
	if strings.TrimSpace(endpointID) == "" {
		return ""
	}
	return appEndpointPrefix + endpointID + appEndpointRenderSuffix
}

// cleanAppDevices lower-cases and trims the exe names, drops folders from them, and drops empty rows
func cleanAppDevices(in map[string]string) map[string]string {
	out := map[string]string{}
	for exe, device := range in {
		exe = strings.ToLower(strings.TrimSpace(exe))
		if i := strings.LastIndexAny(exe, `/\`); i >= 0 {
			exe = exe[i+1:]
		}
		device = strings.TrimSpace(device)
		if exe != "" && device != "" {
			out[exe] = device
		}
	}
	return out
}

func copyAppDevices(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func sortedAppDeviceKeys(in map[string]string) []string {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// matchOutputDevice finds the playback device a config name means: the exact name first, then the
// first device whose name has the text in it (case does not matter)
func matchOutputDevice(devices []OutputDevice, want string) (OutputDevice, bool) {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return OutputDevice{}, false
	}
	for _, dev := range devices {
		if strings.ToLower(dev.Name) == want {
			return dev, true
		}
	}
	for _, dev := range devices {
		if strings.Contains(strings.ToLower(dev.Name), want) {
			return dev, true
		}
	}
	return OutputDevice{}, false
}

var (
	appDevLock    sync.Mutex
	appDevApplied = map[string]string{} // exe -> device path set by deej, to reset removed rows
	appDevNote    atomic.Value          // string: what the UI shows when the API is not there
	appDevOnce    sync.Once
)

// appDevicesNote is a short text for the Settings page when per-app output does not work here
func appDevicesNote() string {
	if v, ok := appDevNote.Load().(string); ok {
		return v
	}
	return ""
}

// pidsByExe lists the running process ids for each wanted exe name (lower case)
func pidsByExe(want map[string]bool) map[string][]uint32 {
	out := map[string][]uint32{}
	procs, err := ps.Processes()
	if err != nil {
		return out
	}
	for _, p := range procs {
		exe := strings.ToLower(p.Executable())
		if want[exe] {
			out[exe] = append(out[exe], uint32(p.Pid()))
		}
	}
	return out
}

// applyAppDevices sets the output device of the apps in audio_output.app_devices, and resets apps
// whose row is gone. only (when not nil) limits the work to those exe names (new audio sessions)
func (d *Deej) applyAppDevices(only map[string]bool) {
	if !appOutputSupported || d == nil || d.config == nil {
		return
	}
	appDevLock.Lock()
	defer appDevLock.Unlock()

	cfg := d.config.AudioOutput.AppDevices
	targets := map[string]string{} // exe -> device path, "" = back to the default
	for exe := range appDevApplied {
		if _, ok := cfg[exe]; !ok {
			targets[exe] = ""
		}
	}
	if len(cfg) > 0 {
		wanted := false
		for exe := range cfg {
			if only == nil || only[exe] {
				wanted = true
			}
		}
		if wanted {
			devices, _, err := listOutputs()
			if err != nil {
				d.logger.Debugw("Could not list sound outputs for app devices", "error", err)
			} else {
				for exe, name := range cfg {
					if only != nil && !only[exe] {
						continue
					}
					dev, ok := matchOutputDevice(devices, name)
					if !ok {
						d.logger.Debugw("No active sound output for the app", "app", exe, "device", name)
						continue
					}
					targets[exe] = appEndpointPath(dev.ID)
				}
			}
		}
	}
	if len(targets) == 0 {
		return
	}

	want := map[string]bool{}
	for exe := range targets {
		want[exe] = true
	}
	pids := pidsByExe(want)
	for _, exe := range sortedAppDeviceKeys(targets) {
		path := targets[exe]
		if len(pids[exe]) > 0 {
			if err := setAppEndpoint(pids[exe], path); err != nil {
				appDevOnce.Do(func() {
					d.logger.Warnw("Windows did not accept a sound output for an app", "app", exe, "error", err)
				})
				appDevNote.Store("This version of Windows does not let deej nuts set the sound output of an app.")
				return
			}
			appDevNote.Store("")
			d.logger.Infow("App sound output set", "app", exe, "processes", len(pids[exe]), "default", path == "")
		}
		if path == "" {
			delete(appDevApplied, exe)
		} else {
			appDevApplied[exe] = path
		}
	}
}
