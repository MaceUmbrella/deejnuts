package deej

import (
	"strings"
)

// app categories a slider can follow with a "deej.<category>" target, e.g. deej.games.
// the slider then controls every running app of that category that isn't put on a slider by name
const (
	categoryGames    = "games"
	categoryMusic    = "music"
	categoryVoice    = "voice"
	categoryBrowsers = "browsers"
)

// CategoryInfo describes a category for the settings window
type CategoryInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	One   string `json:"one"` // what one app of the category is called
}

var allCategories = []CategoryInfo{
	{categoryGames, "Games", "game"},
	{categoryMusic, "Music", "music app"},
	{categoryVoice, "Voice chat", "voice chat app"},
	{categoryBrowsers, "Browsers", "browser"},
}

func categoryInfo(id string) CategoryInfo {
	for _, c := range allCategories {
		if c.ID == id {
			return c
		}
	}
	return CategoryInfo{ID: id, Label: id, One: "app"}
}

func isCategory(name string) bool {
	for _, c := range allCategories {
		if c.ID == name {
			return true
		}
	}
	return false
}

// names are lowercase and without ".exe", so they match on windows and linux alike
var knownApps = map[string]string{
	// music players
	"spotify": categoryMusic, "vlc": categoryMusic, "itunes": categoryMusic, "applemusic": categoryMusic,
	"amazon music": categoryMusic, "amazonmusic": categoryMusic, "tidal": categoryMusic, "deezer": categoryMusic,
	"foobar2000": categoryMusic, "musicbee": categoryMusic, "aimp": categoryMusic, "winamp": categoryMusic,
	"mediamonkey": categoryMusic, "plexamp": categoryMusic, "youtube music": categoryMusic,
	"youtube music desktop app": categoryMusic, "youtubemusic": categoryMusic, "cider": categoryMusic,
	"music.ui": categoryMusic, "microsoft.media.player": categoryMusic, "wmplayer": categoryMusic,
	"qobuz": categoryMusic, "pandora": categoryMusic, "audacious": categoryMusic, "clementine": categoryMusic,
	"strawberry": categoryMusic, "rhythmbox": categoryMusic, "soundcloud": categoryMusic, "dopamine": categoryMusic,
	"mpd": categoryMusic, "nuclear": categoryMusic, "tauon": categoryMusic, "lollypop": categoryMusic,

	// voice chat
	"discord": categoryVoice, "discordptb": categoryVoice, "discordcanary": categoryVoice, "vesktop": categoryVoice,
	"teamspeak": categoryVoice, "ts3client_win64": categoryVoice, "ts3client_win32": categoryVoice,
	"slack": categoryVoice, "zoom": categoryVoice, "teams": categoryVoice, "ms-teams": categoryVoice,
	"skype": categoryVoice, "mumble": categoryVoice, "element": categoryVoice, "signal": categoryVoice,
	"whatsapp": categoryVoice, "telegram": categoryVoice, "guilded": categoryVoice, "webex": categoryVoice,
	"ciscowebexstart": categoryVoice,

	// browsers
	"chrome": categoryBrowsers, "firefox": categoryBrowsers, "msedge": categoryBrowsers, "opera": categoryBrowsers,
	"brave": categoryBrowsers, "vivaldi": categoryBrowsers, "arc": categoryBrowsers, "librewolf": categoryBrowsers,
	"waterfox": categoryBrowsers, "zen": categoryBrowsers, "iexplore": categoryBrowsers, "chromium": categoryBrowsers,
	"floorp": categoryBrowsers, "thorium": categoryBrowsers,

	// games that don't live in a game library folder or use an engine naming pattern
	"league of legends": categoryGames, "cs2": categoryGames, "csgo": categoryGames, "dota2": categoryGames,
	"rocketleague": categoryGames, "gta5": categoryGames, "gta5_enhanced": categoryGames, "overwatch": categoryGames,
	"r5apex": categoryGames, "r5apex_dx12": categoryGames, "eldenring": categoryGames, "cyberpunk2077": categoryGames,
	"witcher3": categoryGames, "destiny2": categoryGames, "pathofexile": categoryGames, "pathofexile_x64": categoryGames,
	"pathofexilesteam": categoryGames, "pathofexile_x64steam": categoryGames, "wow": categoryGames,
	"wowclassic": categoryGames, "hearthstone": categoryGames, "robloxplayerbeta": categoryGames,
	"minecraft.windows": categoryGames, "starfield": categoryGames, "bg3": categoryGames, "bg3_dx11": categoryGames,
	"helldivers2": categoryGames, "rainbowsix": categoryGames, "rainbowsix_vulkan": categoryGames,
	"tslgame": categoryGames, "fallout4": categoryGames, "skyrimse": categoryGames, "terraria": categoryGames,
	"stardew valley": categoryGames, "among us": categoryGames, "osu!": categoryGames, "eurotrucks2": categoryGames,
	"forzahorizon5": categoryGames, "forzahorizon4": categoryGames, "monsterhunterworld": categoryGames,
	"monsterhunterrise": categoryGames, "monsterhunterwilds": categoryGames, "sotgame": categoryGames,
	"warframe.x64": categoryGames, "genshinimpact": categoryGames, "starrail": categoryGames,
	"zenlesszonezero": categoryGames, "diablo iv": categoryGames, "diablo iii64": categoryGames,
	"lostark": categoryGames, "nms": categoryGames, "hades": categoryGames, "hades2": categoryGames,
	"cod": categoryGames, "modernwarfare": categoryGames, "blackops6": categoryGames, "bf2042": categoryGames,
	"bf1": categoryGames, "bfv": categoryGames, "fc24": categoryGames, "fc25": categoryGames, "fc26": categoryGames,
	"valheim": categoryGames, "factorio": categoryGames, "rimworldwin64": categoryGames, "re4": categoryGames,
	"re2": categoryGames, "re8": categoryGames, "hollow_knight": categoryGames, "celeste": categoryGames,
	"geometrydash": categoryGames, "fortniteclient-win64-shipping": categoryGames, "witcher3_dx12": categoryGames,
	"thefinals": categoryGames, "marvel-win64-shipping": categoryGames, "deadlock": categoryGames,
	"project8": categoryGames, "rust": categoryGames, "rustclient": categoryGames, "pubg": categoryGames,
	"eldenringnightreign": categoryGames, "arc raiders": categoryGames, "pioneergame": categoryGames,
}

// launchers, helpers and anti-cheat that live in game folders but aren't games
var notGames = map[string]bool{
	"steam": true, "steamwebhelper": true, "steamservice": true, "steamerrorreporter": true, "steamerrorreporter64": true,
	"epicgameslauncher": true, "epicwebhelper": true, "galaxyclient": true, "galaxyclient helper": true,
	"battle.net": true, "agent": true, "riotclientservices": true, "riotclientux": true, "riotclientuxrender": true,
	"eadesktop": true, "eabackgroundservice": true, "origin": true, "originwebhelperservice": true,
	"upc": true, "ubisoftconnect": true, "uplaywebcore": true, "launcher": true, "rockstarservice": true,
	"socialclubhelper": true, "playgtav": true, "crashreportclient": true, "unrealcefsubprocess": true,
	"easyanticheat": true, "easyanticheat_eos": true, "easyanticheat_eos_setup": true, "beservice": true,
	"beservice_x64": true, "vgtray": true, "unitycrashhandler64": true, "unitycrashhandler32": true,
	"crashhandler": true, "crashreporter": true, "gameoverlayui": true, "gameoverlayui64": true,
	"xboxpcapp": true, "gamingservices": true, "overwolf": true, "medal": true, "nvcontainer": true,
	"nvidia share": true, "obs64": true, "itch": true, "amazongames": true, "playnite.desktopapp": true,
}

// folders games get installed into by the common stores and launchers
var gameFolderMarkers = []string{
	`\steamapps\common\`, `/steamapps/common/`,
	`\epic games\`, `\gog galaxy\games\`, `\gog games\`, `\xboxgames\`, `\riot games\`,
	`\ea games\`, `\origin games\`, `\ubisoft game launcher\games\`, `\rockstar games\`,
	`\itch\apps\`, `\amazon games\library\`, `\battle.net\games\`, `\blizzard games\`,
	`\heroic\`, `/heroic/`, `/lutris/`, `\games\`, `/games/`,
}

// unreal engine builds are named "<project>-Win64-Shipping.exe"
var gameNameSuffixes = []string{"-win64-shipping", "-wingdk-shipping", "-win64-test", "_win64_shipping"}

func normalizeAppName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.TrimSuffix(name, ".exe")
}

// classifyApp returns the category of a process from its name and, when known, its full path.
// an empty string means it doesn't belong to any category
func classifyApp(processName string, processPath string) string {
	name := normalizeAppName(processName)
	if name == "" {
		return ""
	}

	if category, ok := knownApps[name]; ok {
		return category
	}

	if notGames[name] {
		return ""
	}

	for _, suffix := range gameNameSuffixes {
		if strings.HasSuffix(name, suffix) {
			return categoryGames
		}
	}

	path := strings.ToLower(processPath)
	if path != "" {
		for _, marker := range gameFolderMarkers {
			if strings.Contains(path, marker) {
				return categoryGames
			}
		}
	}

	return ""
}

// processPather is implemented by sessions that know their process's executable path
type processPather interface {
	ProcessPath() string
}
