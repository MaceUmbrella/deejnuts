package deej

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// viper reads an unquoted on or off in config.yaml as a yes/no value: the readers must still
// understand it
func TestOnOffValuesInConfigAreRead(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	raw := "automations:\n  games: off\n  music: ask\n  volume_overlay_percent: on\n"
	if err := v.ReadConfig(strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	a := automationsFromMap(v.GetStringMapString(configKeyAutomations))
	if a.Modes[categoryGames] != automationOff {
		t.Errorf("games: off read as %q", a.Modes[categoryGames])
	}
	if a.Modes[categoryMusic] != automationAsk {
		t.Errorf("music: ask read as %q", a.Modes[categoryMusic])
	}
	if a.OverlayPercent != overlayPercentOn {
		t.Errorf("volume_overlay_percent: on read as %q", a.OverlayPercent)
	}
}
