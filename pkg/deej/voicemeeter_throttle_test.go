package deej

import (
	"sync"
	"testing"
	"time"
)

type vmSlow struct {
	lock    sync.Mutex
	got     []float32
	release chan struct{}
	closed  bool
}

func (s *vmSlow) SetGain(t extTarget, v float32) {
	<-s.release
	s.lock.Lock()
	s.got = append(s.got, v)
	s.lock.Unlock()
}
func (s *vmSlow) Status() (bool, string) { return true, "" }
func (s *vmSlow) Close()                 { s.closed = true }

func TestVMThrottledNeverBlocksAndSendsLast(t *testing.T) {
	inner := &vmSlow{release: make(chan struct{})}
	w := newVMThrottled(inner, time.Millisecond)
	tgt := extTarget{Kind: extVM, Name: "Strip", Idx: 0}
	start := time.Now()
	for i := 0; i <= 100; i++ {
		w.SetGain(tgt, float32(i)/100)
	}
	if time.Since(start) > time.Second {
		t.Fatal("SetGain blocked while the DLL call was slow")
	}
	close(inner.release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		inner.lock.Lock()
		n := len(inner.got)
		last := float32(-1)
		if n > 0 {
			last = inner.got[n-1]
		}
		inner.lock.Unlock()
		if last == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	w.Close()
	inner.lock.Lock()
	defer inner.lock.Unlock()
	if len(inner.got) == 0 || inner.got[len(inner.got)-1] != 1 {
		t.Fatalf("last value was not applied: %v", inner.got)
	}
	if !inner.closed {
		t.Fatal("inner was not closed")
	}
	w.SetGain(tgt, 0.5) // after close: no panic, no new sender
	if len(w.senders) != 0 {
		t.Fatal("sender started after close")
	}
}
