package deej

import "testing"

func TestClassifyApp(t *testing.T) {
	cases := []struct{ name, path, want string }{
		{"Spotify.exe", "", categoryMusic},
		{"vlc.exe", "", categoryMusic},
		{"iTunes.exe", "", categoryMusic},
		{"AppleMusic.exe", "", categoryMusic},
		{"Discord.exe", "", categoryVoice},
		{"chrome.exe", "", categoryBrowsers},
		{"Cyberpunk2077.exe", "", categoryGames},
		{"Palworld-Win64-Shipping.exe", "", categoryGames},
		{"SomeIndie.exe", `D:\SteamLibrary\steamapps\common\Some Indie\SomeIndie.exe`, categoryGames},
		{"Game.exe", `C:\Program Files\Epic Games\Thing\Game.exe`, categoryGames},
		{"steam.exe", `C:\Program Files (x86)\Steam\steam.exe`, ""},
		{"EpicGamesLauncher.exe", `C:\Program Files (x86)\Epic Games\Launcher\EpicGamesLauncher.exe`, ""},
		{"notepad.exe", `C:\Windows\notepad.exe`, ""},
		{"spotify", "", categoryMusic},
	}
	for _, c := range cases {
		if got := classifyApp(c.name, c.path); got != c.want {
			t.Errorf("classifyApp(%q, %q) = %q, want %q", c.name, c.path, got, c.want)
		}
	}
}
