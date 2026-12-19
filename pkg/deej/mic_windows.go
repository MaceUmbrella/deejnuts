package deej

import (
	"errors"
	"fmt"
	"time"

	wca "github.com/moutend/go-wca"
)

const micSupported = true

// onOutputThread runs the calls on the shared COM thread. each call waits for its result
func micCall[T any](fn func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	res := make(chan result, 1)
	if runErr := onOutputThread(func() {
		v, err := fn()
		res <- result{v, err}
	}); runErr != nil {
		var zero T
		return zero, runErr
	}
	select {
	case r := <-res:
		return r.v, r.err
	case <-time.After(15 * time.Second):
		var zero T
		return zero, errors.New("Windows did not answer in time.")
	}
}

// listInputs returns the active capture devices
func listInputs() ([]InputDevice, error) {
	return micCall(func() ([]InputDevice, error) {
		var enum *wca.IMMDeviceEnumerator
		if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enum); err != nil {
			return nil, fmt.Errorf("create device enumerator: %w", err)
		}
		defer enum.Release()

		defaultID := ""
		var def *wca.IMMDevice
		if err := enum.GetDefaultAudioEndpoint(wca.ECapture, wca.EConsole, &def); err == nil && def != nil {
			defaultID, _ = deviceID(def)
			def.Release()
		}

		var coll *wca.IMMDeviceCollection
		if err := enum.EnumAudioEndpoints(wca.ECapture, wca.DEVICE_STATE_ACTIVE, &coll); err != nil {
			return nil, fmt.Errorf("list microphones: %w", err)
		}
		defer coll.Release()
		var count uint32
		if err := coll.GetCount(&count); err != nil {
			return nil, fmt.Errorf("count microphones: %w", err)
		}
		devices := []InputDevice{}
		for i := uint32(0); i < count; i++ {
			var dev *wca.IMMDevice
			if err := coll.Item(i, &dev); err != nil {
				continue
			}
			func() {
				defer dev.Release()
				id, err := deviceID(dev)
				if err != nil {
					return
				}
				var store *wca.IPropertyStore
				if err := dev.OpenPropertyStore(wca.STGM_READ, &store); err != nil {
					return
				}
				defer store.Release()
				value := &wca.PROPVARIANT{}
				if err := store.GetValue(&wca.PKEY_Device_FriendlyName, value); err != nil {
					return
				}
				devices = append(devices, InputDevice{ID: id, Name: propString(value), Default: id == defaultID})
			}()
		}
		return devices, nil
	})
}

// defaultMicVolume runs fn with the endpoint volume of the default capture device
func defaultMicVolume(fn func(v *wca.IAudioEndpointVolume) error) error {
	var enum *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enum); err != nil {
		return fmt.Errorf("create device enumerator: %w", err)
	}
	defer enum.Release()
	var dev *wca.IMMDevice
	if err := enum.GetDefaultAudioEndpoint(wca.ECapture, wca.EConsole, &dev); err != nil || dev == nil {
		return errors.New("There is no microphone.")
	}
	defer dev.Release()
	var vol *wca.IAudioEndpointVolume
	if err := dev.Activate(wca.IID_IAudioEndpointVolume, wca.CLSCTX_ALL, nil, &vol); err != nil {
		return fmt.Errorf("activate endpoint volume: %w", err)
	}
	defer vol.Release()
	return fn(vol)
}

// micMuted tells if the default microphone is muted
func micMuted() (bool, error) {
	return micCall(func() (bool, error) {
		muted := false
		err := defaultMicVolume(func(v *wca.IAudioEndpointVolume) error { return v.GetMute(&muted) })
		return muted, err
	})
}

// setMicMuted mutes or unmutes the default microphone
func setMicMuted(mute bool) error {
	_, err := micCall(func() (struct{}, error) {
		return struct{}{}, defaultMicVolume(func(v *wca.IAudioEndpointVolume) error { return v.SetMute(mute, nil) })
	})
	return err
}
