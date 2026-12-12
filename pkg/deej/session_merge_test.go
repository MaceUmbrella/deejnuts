package deej

import (
	"reflect"
	"testing"
)

func TestMergeKeys(t *testing.T) {
	got := mergeKeys([]string{"discord.exe", "chrome.exe", "discord.exe", "discord.exe"})
	if want := []string{"discord.exe", "chrome.exe"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeKeys = %v, want %v", got, want)
	}
}
