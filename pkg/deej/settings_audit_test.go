package deej

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// auditOverrides gives the fields that only accept certain values a valid non-default value.
// every other field gets a generated value (see auditFill)
func auditOverrides() map[string]interface{} {
	modes := map[string]string{}
	for i, c := range allCategories {
		modes[c.ID] = []string{automationAsk, automationOff}[i%2]
	}
	return map[string]interface{}{
		"COMPort":                      "COM7",
		"BaudRate":                     19200,
		"NoiseReduction":               "high",
		"SessionRefreshInterval":       30,
		"SliderCurve":                  curveLog,
		"SliderDeadzone":               7,
		"ModeSliderEnds":               20,
		"BoardLights":                  boardLightsModes,
		"Automations.Modes":            modes,
		"Automations.RampSeconds":      3.5,
		"Automations.OverlayPosition":  "top-left",
		"Automations.OverlayShow":      overlayShowAll,
		"Automations.OverlayDirection": overlayDirectionVertical,
		"Automations.OverlaySpacing":   9,
		"Automations.OverlaySize":      125,
		"Automations.OverlayOpacity":   80,
		"Automations.OverlaySeconds":   2.5,
		"Automations.OverlayLook":      "deej",
		"Automations.OverlayPercent":   "on",
		"Automations.OverlayMonitor":   `\\.\DISPLAY2`,
		"Appearance.Theme":             "dark",
		"Appearance.Accent":            "#aabbcc",
		"Appearance.Scale":             120,
		"Appearance.SliderLayout":      sliderLayoutHorizontal,
		"Appearance.SplashDelay":       5,
		"Hotkeys.SliderModifiers":      "ctrl+shift",
		"Hotkeys.SliderStep":           10,
		"Hotkeys.SliderStart":          sliderStartRemember,
		"Hotkeys.MicPushMode":          micPushMute,
		"Modes.Limits.Max":             40,
		"Outputs.Slider":               1,
		"Outputs.Type":                 outputTypeOSC,
		"OBS.Port":                     4456,
		"Outputs.Method":               "POST",
	}
}

// fields that are not saved (or only have one valid value), so they can stay at their default
var auditExempt = map[string]bool{
	"Appearance.AccentResolved": true, // sent to the pages, never saved
	"Hotkeys.SliderKeys":        true, // always "steps"
}

type auditFiller struct {
	n         int
	overrides map[string]interface{}
}

// fill sets v (and everything below it) to a non-default valid value. def is the default value
// at the same place, so booleans flip and numbers differ
func (f *auditFiller) fill(path string, v, def reflect.Value) {
	if o, ok := f.overrides[path]; ok && o != nil {
		v.Set(reflect.ValueOf(o).Convert(v.Type()))
		return
	}
	if auditExempt[path] {
		return
	}
	f.n++
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(!def.Bool())
	case reflect.Int:
		v.SetInt(int64(3 + f.n%7))
	case reflect.Float64:
		v.SetFloat(4.5)
	case reflect.String:
		v.SetString(fmt.Sprintf("s%d", f.n))
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if !v.Type().Field(i).IsExported() {
				continue
			}
			f.fill(joinPath(path, v.Type().Field(i).Name), v.Field(i), def.Field(i))
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := 0; i < 2; i++ {
			f.fill(path, v.Index(i), reflect.Zero(v.Type().Elem()))
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		for _, key := range []string{"1", "3"} {
			elem := reflect.New(v.Type().Elem()).Elem()
			f.fill(path, elem, reflect.Zero(elem.Type()))
			v.SetMapIndex(reflect.ValueOf(key), elem)
		}
	default:
		panic("settings audit: unsupported kind " + v.Kind().String() + " at " + path)
	}
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// auditDiff lists the leaf paths where a and b differ
func auditDiff(path string, a, b reflect.Value, out *[]string) {
	switch a.Kind() {
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			if a.Type().Field(i).IsExported() {
				auditDiff(joinPath(path, a.Type().Field(i).Name), a.Field(i), b.Field(i), out)
			}
		}
	case reflect.Slice:
		if a.Len() != b.Len() {
			*out = append(*out, fmt.Sprintf("%s: length %d != %d (%v vs %v)", path, a.Len(), b.Len(), a.Interface(), b.Interface()))
			return
		}
		for i := 0; i < a.Len(); i++ {
			auditDiff(fmt.Sprintf("%s[%d]", path, i), a.Index(i), b.Index(i), out)
		}
	case reflect.Map:
		keys := map[string]bool{}
		for _, k := range a.MapKeys() {
			keys[k.String()] = true
		}
		for _, k := range b.MapKeys() {
			keys[k.String()] = true
		}
		names := []string{}
		for k := range keys {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			av, bv := a.MapIndex(reflect.ValueOf(k)), b.MapIndex(reflect.ValueOf(k))
			if !av.IsValid() || !bv.IsValid() {
				*out = append(*out, fmt.Sprintf("%s[%s]: missing on one side (%v vs %v)", path, k, av, bv))
				continue
			}
			auditDiff(fmt.Sprintf("%s[%s]", path, k), av, bv, out)
		}
	default:
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			*out = append(*out, fmt.Sprintf("%s: wrote %v, read back %v", path, a.Interface(), b.Interface()))
		}
	}
}

// auditNonDefault lists the leaf paths where v still has the default value
func auditNonDefault(path string, v, def reflect.Value, out *[]string) {
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				auditNonDefault(joinPath(path, v.Type().Field(i).Name), v.Field(i), def.Field(i), out)
			}
		}
	case reflect.Slice, reflect.Map:
		if v.Len() == 0 {
			*out = append(*out, path)
		}
		// element values are generated and never equal to a default
	default:
		if !auditExempt[path] && reflect.DeepEqual(v.Interface(), def.Interface()) {
			*out = append(*out, path)
		}
	}
}

// TestEditableConfigRoundTripAllFields sets every EditableConfig field to a non-default valid
// value, writes it with the real writer, loads the file the way deej does and compares each
// field. a new field that the writer or the reader does not support fails here
func TestEditableConfigRoundTripAllFields(t *testing.T) {
	def := defaultEditableConfig()
	ec := defaultEditableConfig()
	f := &auditFiller{overrides: auditOverrides()}
	f.fill("", reflect.ValueOf(&ec).Elem(), reflect.ValueOf(def))
	// outputs are checked per type when config.yaml is read: one valid entry of each type, with all its fields
	ec.Outputs = []OutputConfig{
		{Slider: 1, Type: outputTypeHTTP, URL: "http://127.0.0.1/{value}", Method: "POST", Body: "b{value}"},
		{Slider: 1, Type: outputTypeMQTT, Broker: "127.0.0.1:1883", Topic: "deej/a", Username: "u", Password: "p", Retain: true},
		{Slider: 1, Type: outputTypeOSC, Host: "127.0.0.1:9000", Address: "/deej/audit"},
	}

	// the fields in the generated config must all be non-default, or the test proves nothing
	var same []string
	auditNonDefault("", reflect.ValueOf(ec), reflect.ValueOf(def), &same)
	if len(same) > 0 {
		t.Fatalf("test setup: these fields are still at the default value: %v", same)
	}

	out, err := applyEditableConfig(defaultConfigTemplate, ec)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	if err := v.ReadInConfig(); err != nil {
		t.Fatalf("written file does not load: %v\n%s", err, out)
	}
	cc := &CanonicalConfig{logger: zap.NewNop().Sugar(), userConfig: v, internalConfig: viper.New()}
	if err := cc.populateFromVipers(); err != nil {
		t.Fatal(err)
	}
	got := cc.Editable()

	var diffs []string
	auditDiff("", reflect.ValueOf(ec), reflect.ValueOf(got), &diffs)
	if len(diffs) > 0 {
		t.Fatalf("fields that did not survive save + load:\n  %s\n\nfile:\n%s", strings.Join(diffs, "\n  "), out)
	}

	// saving again must not change the file (stable output)
	again, err := applyEditableConfig(out, got)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(out) {
		t.Errorf("second save changed the file:\n%s", again)
	}
}
