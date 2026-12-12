package deej

import (
	"os"
	"runtime"
	"strconv"
	"testing"

	"go.uber.org/zap"
)

type leakSample struct {
	heap       uint64
	goroutines int
	handles    uint32
}

func takeLeakSample(t *testing.T) leakSample {
	t.Helper()
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	h := handleCount(t)
	return leakSample{ms.HeapAlloc, runtime.NumGoroutine(), h}
}

// TestLiveLeak runs the real (read only) WASAPI enumeration many times and prints heap, goroutine
// and handle counts. Growth between the samples means a leak.
// Run: DEEJ_LEAK_LIVE=1 go test ./pkg/deej -run TestLiveLeak -v -count=1
func TestLiveLeak(t *testing.T) {
	if os.Getenv("DEEJ_LEAK_LIVE") != "1" {
		t.Skip("set DEEJ_LEAK_LIVE=1")
	}

	sf, err := newSessionFinder(zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	defer sf.Release()

	steps := map[string]func(){
		"sessionFinder": func() {
			sessions, err := sf.GetAllSessions()
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range sessions {
				s.Release()
			}
		},
		// the same, and reads every level meter before the release
		"meters": func() {
			sessions, err := sf.GetAllSessions()
			if err != nil {
				t.Fatal(err)
			}
			metered := 0
			for _, s := range sessions {
				if p, ok := s.(peaker); ok {
					if v := p.Peak(); v < 0 || v > 1 {
						t.Errorf("%s: peak %v out of range", s.Key(), v)
					}
					metered++
				}
			}
			if metered == 0 {
				t.Error("no session has a level meter")
			}
			for _, s := range sessions {
				s.Release()
			}
		},
		"listOutputs": func() {
			if _, _, err := listOutputs(); err != nil {
				t.Fatal(err)
			}
		},
	}

	for _, name := range []string{"sessionFinder", "meters", "listOutputs"} {
		step := steps[name]
		step() // warm up: COM thread, caches
		start := takeLeakSample(t)
		var s100 leakSample
		for i := 1; i <= leakRounds(); i++ {
			step()
			if i == leakRounds()/3 {
				s100 = takeLeakSample(t)
			}
		}
		end := takeLeakSample(t)
		t.Logf("%-14s start: heap=%dK goroutines=%d handles=%d", name, start.heap/1024, start.goroutines, start.handles)
		t.Logf("%-14s @%d: heap=%dK goroutines=%d handles=%d", name, leakRounds()/3, s100.heap/1024, s100.goroutines, s100.handles)
		t.Logf("%-14s @%d: heap=%dK goroutines=%d handles=%d", name, leakRounds(), end.heap/1024, end.goroutines, end.handles)
		if end.goroutines > start.goroutines+2 {
			t.Errorf("%s: goroutine growth %d -> %d", name, start.goroutines, end.goroutines)
		}
		if end.handles > start.handles+30 {
			t.Errorf("%s: handle growth %d -> %d", name, start.handles, end.handles)
		}
	}
}

// leakRounds is 300, or DEEJ_LEAK_ROUNDS for a longer run
func leakRounds() int {
	if n, err := strconv.Atoi(os.Getenv("DEEJ_LEAK_ROUNDS")); err == nil && n >= 3 {
		return n
	}
	return 300
}
