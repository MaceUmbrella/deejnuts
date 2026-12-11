package deej

import (
	"path/filepath"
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

func TestParseLibraryFoldersNewFormat(t *testing.T) {
	vdf := "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"C:\\\\Program Files (x86)\\\\Steam\"\n\t\t\"apps\"\n\t\t{\n\t\t\t\"228980\"\t\t\"1\"\n\t\t}\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"D:\\\\GAMES\\\\Steam Library\"\n\t}\n}\n"
	got := parseLibraryFolders(vdf)
	want := []string{`C:\Program Files (x86)\Steam`, `D:\GAMES\Steam Library`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestParseEpicManifest(t *testing.T) {
	dir, exe := parseEpicManifest([]byte(`{"FormatVersion":0,"DisplayName":"Fortnite","InstallLocation":"D:/GAMES/Epic Games/Fortnite","LaunchExecutable":"FortniteGame/Binaries/Win64/FortniteBootstrapper.exe"}`))
	if dir != filepath.FromSlash("D:/GAMES/Epic Games/Fortnite") || exe != filepath.FromSlash("FortniteGame/Binaries/Win64/FortniteBootstrapper.exe") {
		t.Fatalf("got %q %q", dir, exe)
	}
	if d, e := parseEpicManifest([]byte(`not json`)); d != "" || e != "" {
		t.Fatalf("bad json gave %q %q", d, e)
	}
}

func TestIsJunk(t *testing.T) {
	for _, n := range []string{"unins000.exe", "UnityCrashHandler64.exe", "vcredist_x86.exe", "DXSETUP.exe", "Elytra-Setup.exe", "CrashReportClient.exe", "EpicWebHelper.exe"} {
		if !isJunkExe(n) {
			t.Errorf("%s should be junk", n)
		}
	}
	for _, n := range []string{"MCC-Win64-Shipping.exe", "stremio-shell-ng.exe", "t6zm.exe"} {
		if isJunkExe(n) {
			t.Errorf("%s should not be junk", n)
		}
	}
	if !isJunkDir("_CommonRedist") || !isJunkDir("Game_Data") || isJunkDir("Binaries") || isJunkDir("Win64") {
		t.Error("isJunkDir wrong")
	}
}

func TestFuzzyExeMatch(t *testing.T) {
	paths := map[string]string{
		"wardogsclient-win64-shipping.exe": `D:\Steam\steamapps\common\Wardogs\wardogsclient-win64-shipping.exe`,
		"stremio-shell-ng.exe":             `C:\Users\u\AppData\Local\Programs\Stremio\stremio-shell-ng.exe`,
		"t6zm.exe":                         `D:\Steam\steamapps\common\Black Ops II\t6zm.exe`,
		"chrome.exe":                       `C:\c\chrome.exe`,
		"gate.exe":                         `C:\Windows\gate.exe`,
	}
	for name, want := range map[string]string{
		"wardogs.exe": paths["wardogsclient-win64-shipping.exe"],
		"stremio.exe": paths["stremio-shell-ng.exe"],
		"t6mp.exe":    paths["t6zm.exe"],
		"chr.exe":     "",
		"abc.exe":     "",
		"game.exe":    "", // gate.exe is a sibling name, but outside a game library
	} {
		if got := fuzzyExeMatch(name, paths); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}
