package deej

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// OutputDevice is an active playback device
type OutputDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const configKeyAudioOutput = "audio_output"

// AudioOutput holds the sound output settings
type AudioOutput struct {
	// Devices are the friendly names to switch between. empty = all active playback devices
	Devices []string `json:"devices"`

	// AppDevices maps an exe name (lower case) to a playback device name: that app plays on that
	// device (Windows only)
	AppDevices map[string]string `json:"appDevices"`
}

func cleanDeviceNames(names []string) []string {
	out := []string{}
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// nextOutput picks the device after the current one. it only looks at devices whose name is in
// allowed (case does not matter); when allowed is empty or matches nothing, all devices count
func nextOutput(devices []OutputDevice, currentID string, allowed []string) (OutputDevice, bool) {
	pool := []OutputDevice{}
	for _, dev := range devices {
		for _, name := range allowed {
			if strings.EqualFold(strings.TrimSpace(name), dev.Name) {
				pool = append(pool, dev)
				break
			}
		}
	}
	if len(pool) == 0 {
		pool = devices
	}
	if len(pool) == 0 {
		return OutputDevice{}, false
	}
	for i, dev := range pool {
		if dev.ID == currentID {
			return pool[(i+1)%len(pool)], true
		}
	}
	return pool[0], true
}

var switchOutputLock sync.Mutex

// SwitchOutput sets the next playback device as the Windows default
func (d *Deej) SwitchOutput() error {
	return d.setOutput("")
}

// setOutput sets the playback device with this name, or the next one when name is empty
func (d *Deej) setOutput(name string) error {
	return d.setOutputOpts(name, true)
}

// setOutputOpts is setOutput, with a choice to show the toast (modes switch without one)
func (d *Deej) setOutputOpts(name string, notify bool) error {
	switchOutputLock.Lock()
	defer switchOutputLock.Unlock()

	devices, currentID, err := listOutputs()
	if err != nil {
		return err
	}

	var target OutputDevice
	found := false
	if name != "" {
		for _, dev := range devices {
			if strings.EqualFold(dev.Name, name) {
				target, found = dev, true
				break
			}
		}
		if !found {
			return fmt.Errorf("No sound output with that name is active.")
		}
	} else if target, found = nextOutput(devices, currentID, d.config.AudioOutput.Devices); !found {
		return fmt.Errorf("There is no sound output to switch to.")
	}

	if err := setDefaultOutput(target.ID); err != nil {
		d.logger.Warnw("Could not set the sound output", "device", target.Name, "error", err)
		return fmt.Errorf("Windows did not accept the change.")
	}
	d.logger.Infow("Sound output changed", "device", target.Name)
	if notify {
		d.notifier.Notify("Sound output: "+target.Name, "Windows plays sound on this device now.")
	}

	go func() {
		defer recoverCrash()
		time.Sleep(800 * time.Millisecond)
		d.sessions.refreshSessions(true)
	}()
	return nil
}

type outputsResponse struct {
	Supported    bool           `json:"supported"`
	AppSupported bool           `json:"appSupported"`
	AppNote      string         `json:"appNote"`
	Current      string         `json:"current"`
	Devices      []OutputDevice `json:"devices"`
}

// GET /api/outputs
func (s *settingsServer) handleOutputs(r *http.Request) (interface{}, error) {
	resp := outputsResponse{Supported: outputsSupported, AppSupported: appOutputSupported, AppNote: appDevicesNote(), Devices: []OutputDevice{}}
	if !outputsSupported {
		return resp, nil
	}
	devices, currentID, err := listOutputs()
	if err != nil {
		s.logger.Debugw("Could not list sound outputs", "error", err)
		return resp, nil
	}
	resp.Devices = devices
	for _, dev := range devices {
		if dev.ID == currentID {
			resp.Current = dev.Name
		}
	}
	return resp, nil
}

// POST /api/outputs/switch {"name": optional}
func (s *settingsServer) handleOutputSwitch(r *http.Request) (interface{}, error) {
	if !outputsSupported {
		return nil, fmt.Errorf("Switching the sound output is not available on this system.")
	}
	var body struct {
		Name string `json:"name"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err.Error() != "EOF" {
			return nil, fmt.Errorf("read request: %w", err)
		}
	}
	if err := s.deej.setOutput(strings.TrimSpace(body.Name)); err != nil {
		return nil, err
	}
	return s.handleOutputs(r)
}
