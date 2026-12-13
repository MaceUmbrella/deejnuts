package deej

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// a hand-edited config.yaml with odd values must still load into something that Save accepts,
// or every change in the settings window fails
func TestOddHandEditedValuesCanBeSavedBack(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	raw := "noise_reduction: High\ncom_port: \"\"\n"
	if err := v.ReadConfig(strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	cc := &CanonicalConfig{logger: zap.NewNop().Sugar(), userConfig: v, internalConfig: viper.New()}
	if err := cc.populateFromVipers(); err != nil {
		t.Fatal(err)
	}
	ec := cc.Editable()
	if ec.NoiseReduction != "high" || ec.COMPort != autoCOMPort {
		t.Fatalf("got noise %q, port %q", ec.NoiseReduction, ec.COMPort)
	}
	if _, err := applyEditableConfig(nil, ec); err != nil {
		t.Fatal(err)
	}
	ec.Sliders = [][]string{{"master"}}
	if err := validateEditableConfig(&ec); err != nil {
		t.Fatal(err)
	}
}
