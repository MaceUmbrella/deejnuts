package deej

import (
	"bytes"
	"os"
	"testing"
)

// the settings window embeds settings/changelog.md; the repo shows CHANGELOG.md. keep them equal
func TestChangelogCopiesMatch(t *testing.T) {
	root, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	embedded, err := os.ReadFile("settings/changelog.md")
	if err != nil {
		t.Fatal(err)
	}
	norm := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	if !bytes.Equal(norm(root), norm(embedded)) {
		t.Fatal("CHANGELOG.md and pkg/deej/settings/changelog.md differ: copy CHANGELOG.md over the other")
	}
}
