package deej

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	wca "github.com/moutend/go-wca"
	"golang.org/x/sys/windows"
)

const outputsSupported = true

// IPolicyConfig is undocumented. SetDefaultEndpoint is vtable slot 13 (0-2 IUnknown, then
// GetMixFormat, GetDeviceFormat, ResetDeviceFormat, SetDeviceFormat, GetProcessingPeriod,
// SetProcessingPeriod, GetShareMode, SetShareMode, GetPropertyValue, SetPropertyValue,
// SetDefaultEndpoint = 13, SetEndpointVisibility = 14). Same layout as EarTrumpet and SoundSwitch use.
var (
	clsidPolicyConfigClient = ole.NewGUID("{870af99c-171d-4f9e-af0d-e63df40c2bc9}")
	iidPolicyConfig         = ole.NewGUID("{f8679f50-850a-41cf-9c72-430f290290c8}")
)

const policyConfigSetDefaultEndpoint = 13

// output calls run on one locked OS thread with COM initialized
var (
	outputOnce sync.Once
	outputJobs chan func()
)

func onOutputThread(fn func()) error {
	outputOnce.Do(func() {
		outputJobs = make(chan func())
		go func() {
			defer recoverCrash()
			runtime.LockOSThread()
			// S_FALSE and RPC_E_CHANGED_MODE are fine here, as in the session finder
			if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err == nil {
				defer ole.CoUninitialize()
			}
			for job := range outputJobs {
				job()
			}
		}()
	})

	done := make(chan struct{})
	job := func() {
		defer close(done)
		fn()
	}
	// the worker can still be busy with a call that timed out: never wait for it forever
	select {
	case outputJobs <- job:
	case <-time.After(15 * time.Second):
		return errors.New("Windows did not answer in time.")
	}
	select {
	case <-done:
		return nil
	case <-time.After(15 * time.Second):
		return errors.New("Windows did not answer in time.")
	}
}

// listOutputs returns the active playback devices and the id of the default (console) one
func listOutputs() (devices []OutputDevice, currentID string, err error) {
	// the job writes into its own result and sends it on a buffered channel: after a timeout it may
	// still run, and must not touch the return values of a caller that has gone
	type listResult struct {
		devices []OutputDevice
		id      string
		err     error
	}
	res := make(chan listResult, 1)
	if runErr := onOutputThread(func() {
		var r listResult
		r.devices, r.id, r.err = listOutputsCOM()
		res <- r
	}); runErr != nil {
		return nil, "", runErr
	}
	select {
	case r := <-res:
		if r.devices == nil {
			r.devices = []OutputDevice{}
		}
		return r.devices, r.id, r.err
	case <-time.After(15 * time.Second):
		return nil, "", errors.New("Windows did not answer in time.")
	}
}

func listOutputsCOM() ([]OutputDevice, string, error) {
	var enum *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enum); err != nil {
		return nil, "", fmt.Errorf("create device enumerator: %w", err)
	}
	defer enum.Release()

	currentID := ""
	var def *wca.IMMDevice
	if err := enum.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &def); err == nil && def != nil {
		currentID, _ = deviceID(def)
		def.Release()
	}

	var coll *wca.IMMDeviceCollection
	if err := enum.EnumAudioEndpoints(wca.ERender, wca.DEVICE_STATE_ACTIVE, &coll); err != nil {
		return nil, "", fmt.Errorf("list playback devices: %w", err)
	}
	defer coll.Release()

	var count uint32
	if err := coll.GetCount(&count); err != nil {
		return nil, "", fmt.Errorf("count playback devices: %w", err)
	}

	devices := []OutputDevice{}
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
			devices = append(devices, OutputDevice{ID: id, Name: propString(value)})
		}()
	}
	return devices, currentID, nil
}

// deviceID reads the endpoint id of a device. Do not use go-wca IMMDevice.GetId: the pinned
// version keeps the returned string pointer in a uint32, which cuts 64-bit pointers and crashed
// deej (access violation) when the tray menu listed the playback devices (1.6.0 test build)
func deviceID(dev *wca.IMMDevice) (string, error) {
	var p *uint16
	hr, _, _ := syscall.SyscallN(dev.VTable().GetId, uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(&p)))
	if hr != 0 {
		return "", ole.NewError(hr)
	}
	if p == nil {
		return "", errors.New("no device id")
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(p)))
	return windows.UTF16PtrToString(p), nil
}

// setDefaultOutput makes the device the default for console, multimedia and communications
func setDefaultOutput(id string) error {
	res := make(chan error, 1)
	if runErr := onOutputThread(func() { res <- setDefaultOutputCOM(id) }); runErr != nil {
		return runErr
	}
	select {
	case err := <-res:
		return err
	case <-time.After(15 * time.Second):
		return errors.New("Windows did not answer in time.")
	}
}

func setDefaultOutputCOM(id string) error {
	unk, err := ole.CreateInstance(clsidPolicyConfigClient, iidPolicyConfig)
	if err != nil {
		return fmt.Errorf("create IPolicyConfig: %w", err)
	}
	defer unk.Release()

	idPtr, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		return err
	}

	// the first word of a COM object points to its vtable
	vtable := *(**[16]uintptr)(unsafe.Pointer(unk))
	fn := vtable[policyConfigSetDefaultEndpoint]
	for role := uintptr(0); role < 3; role++ { // eConsole, eMultimedia, eCommunications
		hr, _, _ := syscall.SyscallN(fn, uintptr(unsafe.Pointer(unk)), uintptr(unsafe.Pointer(idPtr)), role)
		if hr != 0 {
			return fmt.Errorf("SetDefaultEndpoint role %d: HRESULT 0x%08x", role, uint32(hr))
		}
	}
	runtime.KeepAlive(idPtr)
	return nil
}
