package deej

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// the first run config (and "reset to defaults") must say the same as the shipped default_config.yaml
func TestDefaultEditableConfigMatchesDefaultYaml(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(bytes.NewReader(defaultConfigTemplate)); err != nil {
		t.Fatal(err)
	}
	cc := &CanonicalConfig{logger: zap.NewNop().Sugar(), userConfig: v, internalConfig: viper.New()}
	if err := cc.populateFromVipers(); err != nil {
		t.Fatal(err)
	}

	var diffs []string
	auditDiff("", reflect.ValueOf(defaultEditableConfig()), reflect.ValueOf(cc.Editable()), &diffs)
	if len(diffs) > 0 {
		t.Errorf("defaultEditableConfig differs from default_config.yaml:\n  %s", strings.Join(diffs, "\n  "))
	}
}
