package deej

import (
	"reflect"
	"testing"
	"time"
)

type fakePeakSession struct {
	key  string
	peak float32
}

func (f *fakePeakSession) GetVolume() float32      { return 0 }
func (f *fakePeakSession) SetVolume(float32) error { return nil }
func (f *fakePeakSession) Key() string             { return f.key }
func (f *fakePeakSession) Release()                {}
func (f *fakePeakSession) Peak() float32           { return f.peak }

func TestMaxPeakTakesLoudestSession(t *testing.T) {
	sessions := []Session{&fakePeakSession{"a", 0.2}, &fakePeakSession{"a", 0.7}, &fakeSession{}}
	if got := maxPeak(sessions); got != 0.7 {
		t.Fatalf("maxPeak = %v, want 0.7", got)
	}
	if got := maxPeak(nil); got != 0 {
		t.Fatalf("maxPeak(nil) = %v", got)
	}
}

func TestLevelsForMaxOverTargets(t *testing.T) {
	peaks := map[string]float32{"a.exe": 0.256, "b.exe": 0.9, "c.exe": 1.7}
	keys := [][]string{{"a.exe", "b.exe"}, {"a.exe"}, nil, {"c.exe", "none.exe"}}
	got := levelsFor(keys, func(k string) float32 { return peaks[k] })
	want := []float64{0.9, 0.26, 0, 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("levels = %v, want %v", got, want)
	}
}

func TestLevelCacheWindow(t *testing.T) {
	var c levelCache
	reads := 0
	read := func() []float64 { reads++; return []float64{float64(reads)} }
	t0 := time.Now()

	c.get(t0, 1, read)
	c.get(t0.Add(levelCacheWindow/2), 1, read)
	if reads != 1 {
		t.Fatalf("reads = %d inside the window, want 1", reads)
	}
	if got := c.get(t0.Add(levelCacheWindow), 1, read); reads != 2 || got[0] != 2 {
		t.Fatalf("reads = %d after the window, want 2", reads)
	}
	c.get(t0.Add(levelCacheWindow), 3, read) // different slider count: new reading
	if reads != 3 {
		t.Fatalf("reads = %d after a size change, want 3", reads)
	}
}

func TestSliderLevelsUsesMapping(t *testing.T) {
	s := benchServer()
	sm := s.deej.sessions
	sm.m["chrome.exe"] = []Session{&fakePeakSession{"chrome.exe", 0.3}, &fakePeakSession{"chrome.exe", 0.5}}
	sm.m["firefox.exe"] = []Session{&fakePeakSession{"firefox.exe", 0.4}}
	sm.m[masterSessionName] = []Session{&fakePeakSession{masterSessionName, 0.8}}

	got := sm.sliderLevels(5)
	if got[0] != 0.8 || got[1] != 0.5 {
		t.Fatalf("levels = %v, want master 0.8 and chrome+firefox 0.5", got)
	}
}
