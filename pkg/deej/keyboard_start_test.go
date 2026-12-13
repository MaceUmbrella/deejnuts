package deej

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStartPositionsSkipMaster(t *testing.T) {
	mapping := map[int][]string{0: {"master"}, 1: {"chrome.exe"}, 2: {"master", "spotify.exe"}}
	saved := map[int]float32{0: 0.2, 1: 0.4, 2: 0.6}

	if got := startPositions(sliderStartFull, mapping, saved, 3); !reflect.DeepEqual(got, map[int]float32{1: 1}) {
		t.Fatalf("full = %v", got)
	}
	if got := startPositions(sliderStartRemember, mapping, saved, 3); !reflect.DeepEqual(got, map[int]float32{1: 0.4}) {
		t.Fatalf("remember = %v", got)
	}
	if got := startPositions(sliderStartCurrent, mapping, saved, 3); len(got) != 0 {
		t.Fatalf("current = %v", got)
	}
}

func TestStartPositionsCount(t *testing.T) {
	if got := startPositions(sliderStartRemember, nil, map[int]float32{5: 0.3}, 3); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	// a slider without a mapping entry still gets a value
	if got := startPositions(sliderStartFull, map[int][]string{}, nil, 2); len(got) != 2 {
		t.Fatalf("unmapped = %v", got)
	}
}

func TestKeyboardPositionsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keyboard_sliders.json")
	want := map[int]float32{0: 0.5, 2: 1}
	if err := saveKeyboardPositions(path, want); err != nil {
		t.Fatal(err)
	}
	if got := loadKeyboardPositions(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded %v, want %v", got, want)
	}
	if got := loadKeyboardPositions(filepath.Join(dir, "missing.json")); len(got) != 0 {
		t.Fatalf("missing file = %v", got)
	}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("not json"), 0644)
	if got := loadKeyboardPositions(bad); len(got) != 0 {
		t.Fatalf("bad file = %v", got)
	}
}
