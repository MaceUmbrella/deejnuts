package deej

import (
	"reflect"
	"testing"
)

func TestParseLibraryFolders(t *testing.T) {
	vdf := "\"libraryfolders\"\r\n{\r\n\t\"0\"\r\n\t{\r\n\t\t\"path\"\t\t\"C:\\\\Program Files (x86)\\\\Steam\"\r\n\t\t\"label\"\t\t\"\"\r\n\t}\r\n\t\"1\"\r\n\t{\r\n\t\t\"path\"\t\t\"D:\\\\SteamLibrary\"\r\n\t}\r\n}\r\n"
	got := parseLibraryFolders(vdf)
	want := []string{`C:\Program Files (x86)\Steam`, `D:\SteamLibrary`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCleanDisplayIcon(t *testing.T) {
	cases := map[string]string{
		`"C:\A B\app.exe",0`: `C:\A B\app.exe`,
		`C:\A\app.exe,-12`:   `C:\A\app.exe`,
		`C:\A\app.exe`:       `C:\A\app.exe`,
		`  "C:\A\app.exe"  `: `C:\A\app.exe`,
		``:                   ``,
	}
	for in, want := range cases {
		if got := cleanDisplayIcon(in); got != want {
			t.Errorf("cleanDisplayIcon(%q) = %q, want %q", in, got, want)
		}
	}
}
