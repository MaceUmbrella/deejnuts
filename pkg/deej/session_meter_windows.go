package deej

import (
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	wca "github.com/moutend/go-wca"
)

// go-wca has no IAudioMeterInformation, so this is the part of it deej needs
var iidAudioMeterInformation = ole.NewGUID("{C02216F6-8C67-4B5B-9D00-D008E73E0064}")

type audioMeter struct {
	ole.IUnknown
}

type audioMeterVtbl struct {
	ole.IUnknownVtbl
	GetPeakValue            uintptr
	GetMeteringChannelCount uintptr
	GetChannelsPeakValues   uintptr
	QueryHardwareSupport    uintptr
}

func (m *audioMeter) vtable() *audioMeterVtbl {
	return (*audioMeterVtbl)(unsafe.Pointer(m.RawVTable))
}

// peak reads the highest level (0-1) of all channels. it gives 0 when the call fails
func (m *audioMeter) peak() float32 {
	var v float32
	hr, _, _ := syscall.Syscall(m.vtable().GetPeakValue, 2, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&v)), 0)
	if hr != 0 {
		return 0
	}
	return v
}

// sessionMeter gets the meter of an audio session. nil when the session has none
func sessionMeter(control *wca.IAudioSessionControl2) *audioMeter {
	dispatch, err := control.QueryInterface(iidAudioMeterInformation)
	if err != nil || dispatch == nil {
		return nil
	}
	return (*audioMeter)(unsafe.Pointer(dispatch))
}

// deviceMeter gets the meter of an audio device. nil when the device has none
func deviceMeter(device *wca.IMMDevice) *audioMeter {
	var meter *audioMeter
	if err := device.Activate(iidAudioMeterInformation, wca.CLSCTX_ALL, nil, &meter); err != nil {
		return nil
	}
	return meter
}

func releaseMeter(m *audioMeter) {
	if m != nil {
		m.Release()
	}
}
