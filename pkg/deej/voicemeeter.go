package deej

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Voicemeeter is controlled through its remote API (Windows only). Targets: vm:strip0-7, vm:bus0-7.

const (
	vmDefaultDir     = `C:\Program Files (x86)\VB\Voicemeeter`
	vmUninstallKey   = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\VB:Voicemeeter {17359A74-1236-5467}`
	vmDLLName        = "VoicemeeterRemote64.dll"
	vmStatusNoInstal = "Voicemeeter is not installed"
)

// voicemeeterDirFromUninstall gets the install folder from the UninstallString value of the
// registry key, for example `"C:\Program Files (x86)\VB\Voicemeeter\VoicemeeterSetup.exe" /x`
func voicemeeterDirFromUninstall(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			s = s[1 : 1+end]
		} else {
			s = s[1:]
		}
	} else if i := strings.LastIndex(strings.ToLower(s), ".exe"); i >= 0 {
		s = s[:i+4]
	}
	// the path is a Windows path on every platform; filepath only works for the host
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		return filepath.FromSlash(strings.ReplaceAll(s[:i], `\`, "/"))
	}
	return ""
}

// voicemeeterRemote is what the rest of deej uses
type voicemeeterRemote interface {
	// SetGain sets Strip[n].Gain or Bus[n].Gain from a slider position (0..1)
	SetGain(t extTarget, v float32)
	// Status says if Voicemeeter can be used, with a short text for the window
	Status() (installed bool, text string)
	Close()
}

const vmSendEvery = 40 * time.Millisecond

// vmThrottled puts a throttled sender in front of a voicemeeterRemote, one per target, so the
// slider path never waits for the login or the DLL call. The last value is always sent.
type vmThrottled struct {
	inner voicemeeterRemote
	every time.Duration

	lock    sync.Mutex
	closed  bool
	senders map[extTarget]*throttled
}

func newVMThrottled(inner voicemeeterRemote, every time.Duration) *vmThrottled {
	return &vmThrottled{inner: inner, every: every, senders: map[extTarget]*throttled{}}
}

func (w *vmThrottled) SetGain(t extTarget, v float32) {
	w.lock.Lock()
	if w.closed {
		w.lock.Unlock()
		return
	}
	th := w.senders[t]
	if th == nil {
		th = newThrottled(w.every, 0, func(v float32) error {
			w.inner.SetGain(t, v)
			return nil
		}, nil)
		w.senders[t] = th
	}
	w.lock.Unlock()
	th.submit(v)
}

func (w *vmThrottled) Status() (bool, string) { return w.inner.Status() }

func (w *vmThrottled) Close() {
	w.lock.Lock()
	w.closed = true
	senders := w.senders
	w.senders = map[extTarget]*throttled{}
	w.lock.Unlock()
	for _, th := range senders {
		th.close()
	}
	w.inner.Close()
}
