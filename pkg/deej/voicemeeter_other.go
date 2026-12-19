//go:build !windows

package deej

type vmStub struct{}

func newVoicemeeter(logf func(string, error)) voicemeeterRemote { return vmStub{} }

func (vmStub) SetGain(extTarget, float32) {}
func (vmStub) Status() (bool, string)     { return false, "Voicemeeter works on Windows only" }
func (vmStub) Close()                     {}

const vmSupported = false
