package deej

import (
	"os"
	"testing"
)

func TestSaveKeepsCopyAndUndoRestores(t *testing.T) {
	old, _ := os.Getwd()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })

	start := defaultConfigTemplate
	if err := os.WriteFile(userConfigFilepath, start, 0644); err != nil {
		t.Fatal(err)
	}
	cc := &CanonicalConfig{}
	ec := defaultEditableConfig()
	ec.COMPort = "COM3"

	// first save changes the file: the copy holds the old file
	if err := cc.Save(ec); err != nil {
		t.Fatal(err)
	}
	if !cc.CanUndo() {
		t.Fatal("no undo copy after a save that changed the file")
	}
	if got, _ := os.ReadFile(undoConfigFilepath); string(got) != string(start) {
		t.Error("the copy is not the file from before the save")
	}

	// undo restores the old file and removes the copy
	if err := cc.Undo(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(userConfigFilepath); string(got) != string(start) {
		t.Error("undo did not restore the old file")
	}
	if cc.CanUndo() {
		t.Error("the copy is still there after undo")
	}
	if cc.Undo() == nil {
		t.Error("a second undo must fail")
	}

	// a save that changes nothing makes no copy
	os.WriteFile(userConfigFilepath, mustApply(t, start, ec), 0644)
	if err := cc.Save(ec); err != nil {
		t.Fatal(err)
	}
	if cc.CanUndo() {
		t.Error("a save with no change made a copy")
	}
}

func mustApply(t *testing.T, raw []byte, ec EditableConfig) []byte {
	out, err := applyEditableConfig(raw, ec)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
