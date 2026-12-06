package deej

import (
	"os"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"go.uber.org/zap"
	"golang.org/x/sys/windows"
)

var procGetProcessHandleCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")

func handleCount(t testing.TB) uint32 {
	var n uint32
	cur, _ := windows.GetCurrentProcess()
	r, _, err := procGetProcessHandleCount.Call(uintptr(cur), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		t.Fatalf("GetProcessHandleCount: %v", err)
	}
	return n
}

func leakTestFinder(t testing.TB) SessionFinder {
	if os.Getenv("DEEJ_LEAK_TEST") != "1" {
		t.Skip("set DEEJ_LEAK_TEST=1 to run")
	}
	sf, err := newSessionFinder(zap.NewNop().Sugar())
	if err != nil {
		t.Fatal(err)
	}
	return sf
}

// refreshOnce mimics production: each refresh runs on a fresh goroutine.
func refreshOnce(t testing.TB, sf SessionFinder) int {
	var wg sync.WaitGroup
	var n int
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		var sessions []Session
		sessions, err = sf.GetAllSessions()
		n = len(sessions)
		for _, s := range sessions {
			s.Release()
		}
	}()
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSessionFinderHandleLeak(t *testing.T) {
	sf := leakTestFinder(t)
	defer sf.Release()

	refreshOnce(t, sf) // warm up
	before := handleCount(t)
	var n int
	for i := 0; i < 200; i++ {
		n = refreshOnce(t, sf)
	}
	after := handleCount(t)
	t.Logf("sessions=%d handles before=%d after=%d growth=%d goroutines=%d",
		n, before, after, int(after)-int(before), runtime.NumGoroutine())
	if after > before+100 {
		t.Errorf("handle leak: %d -> %d", before, after)
	}
}

func BenchmarkGetAllSessions(b *testing.B) {
	sf := leakTestFinder(b)
	defer sf.Release()
	refreshOnce(b, sf)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		refreshOnce(b, sf)
	}
}
