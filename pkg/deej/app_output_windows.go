package deej

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const appOutputSupported = true

// The audio policy factory is undocumented (EarTrumpet uses it too). Class
// "Windows.Media.Internal.AudioPolicyConfig", an IInspectable: slots 0-5 are IUnknown and
// IInspectable, then 19 methods EarTrumpet does not call (6-24), then
// SetPersistedDefaultAudioEndpoint = 25 and GetPersistedDefaultAudioEndpoint = 26.
// The interface id is {ab3d4648...} on Windows 10 21H2 and later and {2a59116d...} before. The slots are the same.
const (
	policySlotRelease = 2
	policySlotSet     = 25
	policySlotGet     = 26
)

var (
	modCombase                    = windows.NewLazySystemDLL("combase.dll")
	procRoGetActivationFactory    = modCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString       = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString       = modCombase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuffer = modCombase.NewProc("WindowsGetStringRawBuffer")

	iidPolicyFactory21H2 = windows.GUID{Data1: 0xab3d4648, Data2: 0xe242, Data3: 0x459f, Data4: [8]byte{0xb0, 0x2f, 0x54, 0x1c, 0x70, 0x30, 0x63, 0x24}}
	iidPolicyFactoryOld  = windows.GUID{Data1: 0x2a59116d, Data2: 0x6c4f, Data3: 0x45e0, Data4: [8]byte{0xa7, 0x4f, 0x70, 0x7e, 0x3f, 0xef, 0x92, 0x58}}
)

func newHString(s string) (uintptr, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString: HRESULT 0x%08x", uint32(hr))
	}
	return h, nil
}

func freeHString(h uintptr) {
	if h != 0 {
		procWindowsDeleteString.Call(h)
	}
}

// policyFactory gets the activation factory object. the caller releases it
func policyFactory() (unsafe.Pointer, error) {
	class, err := newHString("Windows.Media.Internal.AudioPolicyConfig")
	if err != nil {
		return nil, err
	}
	defer freeHString(class)

	var lastHR uintptr
	for _, iid := range []*windows.GUID{&iidPolicyFactory21H2, &iidPolicyFactoryOld} {
		var obj unsafe.Pointer
		hr, _, _ := procRoGetActivationFactory.Call(class, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&obj)))
		if hr == 0 && obj != nil {
			return obj, nil
		}
		lastHR = hr
	}
	return nil, fmt.Errorf("audio policy factory: HRESULT 0x%08x", uint32(lastHR))
}

func policyVTable(obj unsafe.Pointer) *[27]uintptr {
	return *(**[27]uintptr)(obj)
}

func releasePolicy(obj unsafe.Pointer) {
	syscall.SyscallN(policyVTable(obj)[policySlotRelease], uintptr(obj))
}

// setAppEndpoint sets the playback device of the processes, for the console and multimedia roles.
// devicePath "" puts them back on the Windows default
func setAppEndpoint(pids []uint32, devicePath string) error {
	var result error
	if err := onOutputThread(func() { result = setAppEndpointCOM(pids, devicePath) }); err != nil {
		return err
	}
	return result
}

func setAppEndpointCOM(pids []uint32, devicePath string) error {
	obj, err := policyFactory()
	if err != nil {
		return err
	}
	defer releasePolicy(obj)

	var h uintptr // an empty HSTRING is a null handle
	if devicePath != "" {
		if h, err = newHString(devicePath); err != nil {
			return err
		}
		defer freeHString(h)
	}
	fn := policyVTable(obj)[policySlotSet]
	for _, pid := range pids {
		for role := uintptr(0); role < 2; role++ { // eConsole, eMultimedia
			// data flow 0 = eRender
			hr, _, _ := syscall.SyscallN(fn, uintptr(obj), uintptr(pid), 0, role, h)
			if hr != 0 {
				return fmt.Errorf("SetPersistedDefaultAudioEndpoint: HRESULT 0x%08x", uint32(hr))
			}
		}
	}
	runtime.KeepAlive(obj)
	return nil
}

// getAppEndpoint reads the device path set for a process ("" = the default)
func getAppEndpoint(pid uint32) (string, error) {
	var path string
	var result error
	if err := onOutputThread(func() { path, result = getAppEndpointCOM(pid) }); err != nil {
		return "", err
	}
	return path, result
}

func getAppEndpointCOM(pid uint32) (string, error) {
	obj, err := policyFactory()
	if err != nil {
		return "", err
	}
	defer releasePolicy(obj)

	var h uintptr
	hr, _, _ := syscall.SyscallN(policyVTable(obj)[policySlotGet], uintptr(obj), uintptr(pid), 0, 0, uintptr(unsafe.Pointer(&h)))
	if hr != 0 {
		return "", fmt.Errorf("GetPersistedDefaultAudioEndpoint: HRESULT 0x%08x", uint32(hr))
	}
	defer freeHString(h)
	if h == 0 {
		return "", nil
	}
	var n uint32
	p, _, _ := procWindowsGetStringRawBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	if p == 0 || n == 0 {
		return "", nil
	}
	raw := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	return windows.UTF16ToString(unsafe.Slice((*uint16)(raw), n)), nil
}
