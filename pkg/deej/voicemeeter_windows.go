//go:build windows

package deej

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

type vmWindows struct {
	logf func(string, error)

	lock      sync.Mutex
	dll       *syscall.DLL
	login     *syscall.Proc
	logout    *syscall.Proc
	setFloat  *syscall.Proc
	loaded    bool // the DLL load was tried
	nextLoad  time.Time
	closed    bool
	installed bool
	loggedIn  bool
	nextLogin time.Time
	text      string
	lastErr   string
}

func newVoicemeeter(logf func(string, error)) voicemeeterRemote {
	return &vmWindows{logf: logf, text: vmStatusNoInstal}
}

func voicemeeterDir() string {
	for _, access := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, vmUninstallKey, registry.QUERY_VALUE|access)
		if err != nil {
			continue
		}
		s, _, err := k.GetStringValue("UninstallString")
		k.Close()
		if err == nil {
			if dir := voicemeeterDirFromUninstall(s); dir != "" {
				if _, err := os.Stat(filepath.Join(dir, vmDLLName)); err == nil {
					return dir
				}
			}
		}
	}
	if _, err := os.Stat(filepath.Join(vmDefaultDir, vmDLLName)); err == nil {
		return vmDefaultDir
	}
	return ""
}

// load finds and loads the DLL once. Callers hold the lock
func (v *vmWindows) load() {
	if v.loaded || time.Now().Before(v.nextLoad) {
		return
	}
	// a missing install is looked for again later, so Voicemeeter can be installed while deej runs
	v.nextLoad = time.Now().Add(10 * time.Second)
	dir := voicemeeterDir()
	if dir == "" {
		return
	}
	v.loaded = true
	dll, err := syscall.LoadDLL(filepath.Join(dir, vmDLLName))
	if err != nil {
		v.text = "Voicemeeter cannot be used (its DLL did not load)"
		return
	}
	login, e1 := dll.FindProc("VBVMR_Login")
	logout, e2 := dll.FindProc("VBVMR_Logout")
	set, e3 := dll.FindProc("VBVMR_SetParameterFloat")
	if e1 != nil || e2 != nil || e3 != nil {
		v.text = "Voicemeeter cannot be used (its DLL is not correct)"
		return
	}
	v.dll, v.login, v.logout, v.setFloat = dll, login, logout, set
	v.installed = true
	v.text = "Voicemeeter is installed"
}

// ensureLogin logs in once, and again after a failure (not more than every 2 seconds)
func (v *vmWindows) ensureLogin() bool {
	v.load()
	if !v.installed {
		return false
	}
	if v.loggedIn {
		return true
	}
	if time.Now().Before(v.nextLogin) {
		return false
	}
	v.nextLogin = time.Now().Add(2 * time.Second)
	r, _, _ := v.login.Call()
	// 0 = ok, 1 = ok but Voicemeeter is not running
	if int32(r) < 0 {
		v.text = "Voicemeeter is installed, but deej cannot connect to it"
		return false
	}
	v.loggedIn = true
	v.text = "Connected to Voicemeeter"
	return true
}

func (v *vmWindows) SetGain(t extTarget, val float32) {
	v.lock.Lock()
	defer v.lock.Unlock()
	if v.closed || !v.ensureLogin() {
		return
	}
	name := append([]byte(t.vmParam()), 0)
	db := vmGainDB(val)
	// the float goes in the second argument; the Go runtime copies the first four arguments
	// to the integer and the float registers, so the bits are enough
	r, _, _ := v.setFloat.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(math.Float32bits(db)))
	if int32(r) != 0 {
		// -2 or -1: Voicemeeter closed or restarted. log in again next time
		v.loggedIn = false
		v.nextLogin = time.Now().Add(time.Second)
		v.text = "Voicemeeter is installed, but it is not running"
		if v.lastErr != v.text && v.logf != nil {
			v.lastErr = v.text
			v.logf(v.text, nil)
		}
	} else {
		v.lastErr = ""
		v.text = "Connected to Voicemeeter"
	}
}

func (v *vmWindows) Status() (bool, string) {
	v.lock.Lock()
	defer v.lock.Unlock()
	v.load()
	return v.installed, v.text
}

func (v *vmWindows) Close() {
	v.lock.Lock()
	defer v.lock.Unlock()
	v.closed = true
	if v.loggedIn {
		_, _, _ = v.logout.Call()
		v.loggedIn = false
	}
}

const vmSupported = true
