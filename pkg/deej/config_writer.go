package deej

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// the commented config.yaml that ships with deej, used as the starting point on a first run
//
//go:embed default_config.yaml
var defaultConfigTemplate []byte

// EditableConfig is the shape of config.yaml as the settings window sees it
type EditableConfig struct {
	Sliders                [][]string  `json:"sliders"` // index = slider number
	InvertSliders          bool        `json:"invertSliders"`
	COMPort                string      `json:"comPort"`
	BaudRate               int         `json:"baudRate"`
	NoiseReduction         string      `json:"noiseReduction"`
	NoBoard                bool        `json:"noBoard"`
	AutoReconnect          bool        `json:"autoReconnect"`
	StartInTray            bool        `json:"startInTray"`
	SessionRefreshInterval int         `json:"sessionRefreshInterval"`
	Automations            Automations `json:"automations"`
	Appearance             Appearance  `json:"appearance"`

	SliderCurve    string                  `json:"sliderCurve"`
	SliderDeadzone int                     `json:"sliderDeadzone"`
	ModeSliderEnds int                     `json:"modeSliderEnds"`
	SliderOptions  map[string]SliderOption `json:"sliderOptions"` // keyed by slider index

	Hotkeys     Hotkeys     `json:"hotkeys"`
	AudioOutput AudioOutput `json:"audioOutput"`
	Modes       []Mode      `json:"modes"`
	UpdateCheck bool        `json:"updateCheck"`

	Notifications bool `json:"notifications"`

	BoardLights string `json:"boardLights"`

	Outputs []OutputConfig `json:"outputs"`
	OBS     OBSConfig      `json:"obs"`
}

// comments written above keys that the original config.yaml doesn't have yet
var newKeyComments = map[string]string{
	configKeyStartInTray:    "when windows starts deej (--autostart), start in the system tray without opening the settings window",
	configKeyNoBoard:        "no board: deej does not look for a board. use the keyboard sliders and the faders in the tray popup",
	configKeyAutoReconnect:  "keep trying to connect when the board is missing or gets unplugged",
	configKeySessionRefresh: "re-scan audio sessions every this many seconds, so newly opened apps are picked up (0 = only when needed; deej still checks every 10 seconds when a slider controls a category)",
	configKeySliderCurve:    "how slider position maps to volume: linear, log (finer at low volume) or exp (finer at high volume)",
	configKeySliderDeadzone: "percent at each end of a slider that counts as fully off / fully on (0-25)",
	configKeyModeSliderEnds: "percent at each end of the mode selector slider that is cut off, so the top and bottom modes are shorter (0-35)",
	configKeySliderOptions:  "slider names shown in the volume popup, e.g. 0: {name: Games, short_name: G, hide_in_popup: false}",
	configKeyHotkeys:        "global shortcuts (windows). keyboard_sliders: slider_modifiers + 1/q moves slider 1 up/down by slider_step percent, 2/w slider 2, and so on. slider_start: current (start from the app volume), remember (last positions) or full (apps at 100%, master is not changed)",
	configKeyUpdates:        "check github for new deej versions once a day",
	configKeyBoardLights:    "lights on the board (needs the new board program). normal: do nothing, off: lights stay off, modes: the L light blinks the active mode, activity: the TX and RX lights flash with all data",
	configKeyOutputs:        "send slider values to other programs. type: http (url, method GET or POST, body), mqtt (broker host:port, topic, username, password, retain) or osc (host host:port, address). {value} is 0-100 and {value01} is 0.000-1.000 in url and body. passwords are stored here as plain text",
	configKeyOBS:            "OBS link (obs-websocket 5, OBS 28 or newer). set a slider target to obs:<input name>. the password is stored here as plain text",
	configKeyNotifications:  "show pop-up messages (toasts) in the Windows notification area. crash messages always show",
	configKeyAudioOutput:    "sound output switching (windows). devices: names of the playback devices to switch between, empty = all. set hotkeys.switch_output for a shortcut. app_devices: exe name: playback device name, that app plays on that device",
	configKeyModes:          "modes: named sets of changes on top of your normal setup. each mode can limit the volume of apps (limits), switch on when an app is in focus (apps), change the sound output, have a shortcut (hotkey) and change what sliders control (sliders)",
	configKeyAppearance:     "look of the settings window and volume popup. theme: system, light, dark or midnight. slider_layout: vertical or horizontal. touch: bigger hit areas for touch screens. splash: show a start screen when deej starts slowly. splash_delay: seconds to wait before it shows (0-10)",
	configKeyAutomations:    "automations. per category (for sliders set to deej.games, deej.music...): auto, ask or off for new apps",
}

// defaultEditableConfig is what a first run starts with
func defaultEditableConfig() EditableConfig {
	return EditableConfig{
		Sliders:        [][]string{{masterSessionName}},
		COMPort:        autoCOMPort,
		BaudRate:       defaultBaudRate,
		NoiseReduction: "default",
		AutoReconnect:  true,
		NoBoard:        false,
		StartInTray:    true,
		Automations:    defaultAutomations(),
		Appearance:     defaultAppearance(),
		SliderCurve:    curveLinear,
		ModeSliderEnds: defaultModeSliderEnds,
		Hotkeys:        defaultHotkeys(),
		AudioOutput:    AudioOutput{Devices: []string{}, AppDevices: map[string]string{}},
		Modes:          []Mode{},
		UpdateCheck:    true,
		Notifications:  true,
		BoardLights:    boardLightsNormal,
		Outputs:        []OutputConfig{},
		OBS:            defaultOBSConfig(),
	}
}

// Editable returns the current user config in the settings window's shape
func (cc *CanonicalConfig) Editable() EditableConfig {
	ec := EditableConfig{
		InvertSliders:          cc.InvertSliders,
		COMPort:                cc.ConnectionInfo.COMPort,
		BaudRate:               cc.ConnectionInfo.BaudRate,
		NoiseReduction:         cc.NoiseReductionLevel,
		AutoReconnect:          cc.AutoReconnect,
		NoBoard:                cc.NoBoard,
		StartInTray:            cc.StartInTray,
		SessionRefreshInterval: cc.SessionRefreshInterval,
		Automations:            cc.Automations,
		Appearance:             cc.Appearance,
		SliderCurve:            cc.SliderCurve,
		SliderDeadzone:         cc.SliderDeadzone,
		ModeSliderEnds:         cc.ModeSliderEnds,
		SliderOptions:          map[string]SliderOption{},
		Hotkeys:                cc.Hotkeys,
		AudioOutput:            AudioOutput{Devices: append([]string{}, cc.AudioOutput.Devices...), AppDevices: copyAppDevices(cc.AudioOutput.AppDevices)},
		Modes:                  cleanModes(cc.Modes),
		UpdateCheck:            cc.UpdateCheck,
		Notifications:          cc.Notifications,
		BoardLights:            normalizeBoardLights(cc.BoardLights),
		Outputs:                append([]OutputConfig{}, cc.Outputs...),
		OBS:                    cc.OBS,
	}

	for idx, opt := range cc.SliderOptions {
		ec.SliderOptions[strconv.Itoa(idx)] = opt
	}

	if ec.NoiseReduction == "" {
		ec.NoiseReduction = "default"
	}

	// viper is not safe for concurrent use: Load may be reading the file right now
	cc.loadLock.Lock()
	userMapping := cc.userConfig.GetStringMapStringSlice(configKeySliderMapping)
	cc.loadLock.Unlock()

	maxIdx := -1
	for key := range userMapping {
		if idx, err := strconv.Atoi(key); err == nil && idx > maxIdx && idx < 64 {
			maxIdx = idx
		}
	}

	ec.Sliders = make([][]string, maxIdx+1)
	for i := range ec.Sliders {
		ec.Sliders[i] = []string{}
	}

	for key, targets := range userMapping {
		idx, err := strconv.Atoi(key)
		if err != nil || idx < 0 || idx > maxIdx {
			continue
		}
		for _, t := range targets {
			if t = strings.TrimSpace(t); t != "" {
				ec.Sliders[idx] = append(ec.Sliders[idx], t)
			}
		}
	}

	return ec
}

// Save writes the given values into config.yaml, keeping the file's comments and key order.
// deej's file watcher then picks the change up and applies it
func (cc *CanonicalConfig) Save(ec EditableConfig) error {
	if ec.BaudRate <= 0 {
		return fmt.Errorf("invalid baud rate %d", ec.BaudRate)
	}
	switch ec.NoiseReduction {
	case "low", "default", "high":
	default:
		return fmt.Errorf("invalid noise reduction level %q", ec.NoiseReduction)
	}
	if strings.TrimSpace(ec.COMPort) == "" {
		return fmt.Errorf("com port can't be empty")
	}

	raw, err := os.ReadFile(userConfigFilepath)
	existed := err == nil
	if os.IsNotExist(err) {
		raw = defaultConfigTemplate
	} else if err != nil {
		return fmt.Errorf("read config: %w", err)
	}

	out, err := applyEditableConfig(raw, ec)
	if err != nil {
		return err
	}

	// nothing changed: no write, so no reload either
	if bytes.Equal(raw, out) {
		return nil
	}

	// keep the old file for one undo (not when there was no file before)
	if existed {
		if err := os.WriteFile(undoConfigFilepath, raw, 0644); err != nil {
			return fmt.Errorf("write undo copy: %w", err)
		}
	}

	return cc.writeConfig(out)
}

// undoConfigFilepath holds config.yaml as it was before the last settings save
const undoConfigFilepath = userConfigFilepath + ".undo"

// writeConfig replaces config.yaml. our own file watcher reloads after this write, without the
// "loaded again" toast
func (cc *CanonicalConfig) writeConfig(raw []byte) error {
	cc.ExpectOwnWrite()

	// write in place (not via rename) so the file watcher sees a write event
	if err := os.WriteFile(userConfigFilepath, raw, 0644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// undoOfferFor is how long after a save the settings window offers the undo again when it opens
const undoOfferFor = 15 * time.Minute

// CanUndo reports if a recent copy from before the last save exists, so a reopened window does
// not show the Undo bar for an old save
func (cc *CanonicalConfig) CanUndo() bool {
	info, err := os.Stat(undoConfigFilepath)
	return err == nil && time.Since(info.ModTime()) < undoOfferFor
}

// Undo restores the copy from before the last save, then deletes it
func (cc *CanonicalConfig) Undo() error {
	raw, err := os.ReadFile(undoConfigFilepath)
	if err != nil {
		return fmt.Errorf("nothing to undo")
	}
	if err := cc.writeConfig(raw); err != nil {
		return err
	}
	return os.Remove(undoConfigFilepath)
}

func applyEditableConfig(raw []byte, ec EditableConfig) ([]byte, error) {
	var doc yaml.Node
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("existing config.yaml isn't valid YAML: %w", err)
		}
	}

	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("existing config.yaml isn't a key/value mapping")
	}

	root := doc.Content[0]

	setMappingValue(root, configKeySliderMapping, sliderMappingNode(ec.Sliders))
	setMappingValue(root, configKeyInvertSliders, boolNode(ec.InvertSliders))
	setMappingValue(root, configKeyCOMPort, strNode(strings.TrimSpace(ec.COMPort)))
	setMappingValue(root, configKeyBaudRate, intNode(ec.BaudRate))
	setMappingValue(root, configKeyNoiseReductionLevel, strNode(ec.NoiseReduction))
	setMappingValue(root, configKeyNoBoard, boolNode(ec.NoBoard))
	setMappingValue(root, configKeyAutoReconnect, boolNode(ec.AutoReconnect))
	setMappingValue(root, configKeyStartInTray, boolNode(ec.StartInTray))
	setMappingValue(root, configKeySessionRefresh, intNode(ec.SessionRefreshInterval))
	setMappingValue(root, configKeyAutomations, automationsNode(ec.Automations))
	setMappingValue(root, configKeyAppearance, appearanceNode(ec.Appearance))

	curve := ec.SliderCurve
	if !validCurve(curve) {
		curve = curveLinear
	}
	setMappingValue(root, configKeySliderCurve, strNode(curve))
	setMappingValue(root, configKeySliderDeadzone, intNode(clampInt(ec.SliderDeadzone, 0, 25)))
	setMappingValue(root, configKeyModeSliderEnds, intNode(clampInt(ec.ModeSliderEnds, 0, 35)))
	setMappingValue(root, configKeySliderOptions, sliderOptionsNode(ec.SliderOptions))
	setMappingValue(root, configKeyHotkeys, &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		strNode("pause"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.Pause))),
		strNode("switch_output"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.SwitchOutput))),
		strNode("mic_mute"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.MicMute))),
		strNode("mic_push"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.MicPush))),
		strNode("mic_push_mode"), strNode(ec.Hotkeys.normalized().MicPushMode),
		strNode("add_focused"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.AddFocused))),
		strNode("add_focused_slider"), intNode(ec.Hotkeys.normalized().AddFocusedSlider),
		strNode("next_mode"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.NextMode))),
		strNode("previous_mode"), strNode(strings.ToLower(strings.TrimSpace(ec.Hotkeys.PreviousMode))),
		strNode("keyboard_sliders"), boolNode(ec.Hotkeys.KeyboardSliders),
		strNode("slider_modifiers"), strNode(ec.Hotkeys.normalized().SliderModifiers),
		strNode("slider_keys"), strNode(ec.Hotkeys.normalized().SliderKeys),
		strNode("slider_step"), intNode(ec.Hotkeys.normalized().SliderStep),
		strNode("slider_start"), strNode(ec.Hotkeys.normalized().SliderStart),
	}})
	setMappingValue(root, configKeyAudioOutput, audioOutputNode(ec.AudioOutput))
	setMappingValue(root, configKeyModes, modesNode(ec.Modes))
	setMappingValue(root, configKeyOutputs, outputsNode(ec.Outputs))
	setMappingValue(root, configKeyOBS, obsNode(ec.OBS))
	setMappingValue(root, configKeyNotifications, boolNode(ec.Notifications))
	setMappingValue(root, configKeyBoardLights, strNode(normalizeBoardLights(ec.BoardLights)))
	setMappingValue(root, configKeyUpdates, &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		strNode("check"), boolNode(ec.UpdateCheck),
	}})

	var sb strings.Builder
	enc := yaml.NewEncoder(&sb)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	enc.Close()

	return []byte(spaceOutSections(sb.String())), nil
}

// yaml.v3 puts blank lines in and around comment blocks. this keeps consecutive comment lines
// together (also cleans up older files that got blank lines inside a block) and puts exactly one
// blank line before every top-level comment block
func spaceOutSections(s string) string {
	crlf := strings.Contains(s, "\r\n")
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	isComment := func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "#") }
	out := make([]string, 0, len(lines)+8)

	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			// a blank line between two comment lines is dropped
			prev := -1
			for k := len(out) - 1; k >= 0; k-- {
				if strings.TrimSpace(out[k]) != "" {
					prev = k
					break
				}
			}
			next := -1
			for k := i + 1; k < len(lines); k++ {
				if strings.TrimSpace(lines[k]) != "" {
					next = k
					break
				}
			}
			if prev >= 0 && next >= 0 && isComment(out[prev]) && isComment(lines[next]) {
				continue
			}
			out = append(out, line)
			continue
		}

		if i > 0 && strings.HasPrefix(line, "#") && len(out) > 0 && !isComment(out[len(out)-1]) && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, line)
	}

	res := strings.Join(out, "\n")
	if crlf {
		res = strings.ReplaceAll(res, "\n", "\r\n")
	}
	return res
}

// setMappingValue replaces the value of key in a mapping node, or appends the key if it's missing
func setMappingValue(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			old := mapping.Content[i+1]
			value.LineComment = old.LineComment
			mapping.Content[i+1] = value
			return
		}
	}

	keyNode := strNode(key)
	if comment, ok := newKeyComments[key]; ok {
		keyNode.HeadComment = "# " + comment
	}

	mapping.Content = append(mapping.Content, keyNode, value)
}

func sliderMappingNode(sliders [][]string) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode}

	indexes := make([]int, 0, len(sliders))
	for idx := range sliders {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)

	for _, idx := range indexes {
		targets := []string{}
		seen := map[string]bool{}
		for _, t := range sliders[idx] {
			t = strings.TrimSpace(t)
			if t == "" || seen[strings.ToLower(t)] {
				continue
			}
			seen[strings.ToLower(t)] = true
			targets = append(targets, t)
		}

		if len(targets) == 0 {
			continue
		}

		keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(idx)}

		if len(targets) == 1 {
			node.Content = append(node.Content, keyNode, strNode(targets[0]))
			continue
		}

		seq := &yaml.Node{Kind: yaml.SequenceNode}
		for _, t := range targets {
			seq.Content = append(seq.Content, strNode(t))
		}
		node.Content = append(node.Content, keyNode, seq)
	}

	return node
}

func automationsNode(a Automations) *yaml.Node {
	if a.Modes == nil {
		a = defaultAutomations()
	}

	node := &yaml.Node{Kind: yaml.MappingNode}
	for _, c := range allCategories {
		mode := a.mode(c.ID)
		if mode != automationAsk && mode != automationOff {
			mode = automationAuto
		}
		node.Content = append(node.Content, strNode(c.ID), strNode(mode))
	}
	node.Content = append(node.Content,
		strNode("notify_new_apps"), boolNode(a.NotifyNewApps),
		strNode("suggest_similar_apps"), boolNode(a.SuggestSimilar),
		strNode("match_new_apps_to_slider"), boolNode(a.MatchNewApps),
		strNode("smooth_volume_on_connect"), boolNode(a.SmoothVolume),
		strNode("ramp_seconds"), floatNode(clampRampSeconds(a.RampSeconds)),
		strNode("ramp_pickup"), boolNode(a.RampPickup),
		strNode("volume_overlay"), boolNode(a.VolumeOverlay),
		strNode("volume_overlay_position"), strNode(overlayPositionOrDefault(a.OverlayPosition)),
		strNode("volume_overlay_show"), strNode(overlayShowOrDefault(a.OverlayShow)),
		strNode("volume_overlay_direction"), strNode(overlayDirectionOrDefault(a.OverlayDirection)),
		strNode("volume_overlay_spacing"), intNode(clampOverlaySpacing(a.OverlaySpacing)),
		strNode("volume_overlay_size"), intNode(clampOverlaySize(a.OverlaySize)),
		strNode("volume_overlay_opacity"), intNode(clampOverlayOpacity(a.OverlayOpacity)),
		strNode("volume_overlay_seconds"), floatNode(clampOverlaySeconds(a.OverlaySeconds)),
		strNode("volume_overlay_look"), strNode(overlayLookOrDefault(a.OverlayLook)),
		strNode("volume_overlay_percent"), strNode(overlayPercentOrDefault(a.OverlayPercent)),
		strNode("volume_overlay_monitor"), strNode(strings.TrimSpace(a.OverlayMonitor)),
		strNode("follow_default_device"), boolNode(a.FollowDeviceChange))

	return node
}

func sliderOptionsNode(options map[string]SliderOption) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode}

	indexes := []int{}
	for key := range options {
		if idx, err := strconv.Atoi(key); err == nil && idx >= 0 {
			indexes = append(indexes, idx)
		}
	}
	sort.Ints(indexes)

	for _, idx := range indexes {
		opt := options[strconv.Itoa(idx)]
		fields := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		if name := cleanSliderName(opt.Name); name != "" {
			fields.Content = append(fields.Content, strNode("name"), strNode(name))
		}
		if short := cleanShortName(opt.ShortName); short != "" {
			fields.Content = append(fields.Content, strNode("short_name"), strNode(short))
		}
		if opt.HideInPopup {
			fields.Content = append(fields.Content, strNode("hide_in_popup"), boolNode(true))
		}
		if len(fields.Content) == 0 {
			continue
		}
		node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(idx)}, fields)
	}

	return node
}

func overlayPositionOrDefault(p string) string {
	if overlayPositions[p] {
		return p
	}
	return defaultOverlayPosition
}

func appearanceNode(a Appearance) *yaml.Node {
	a = a.normalized()
	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		strNode("theme"), strNode(a.Theme),
		strNode("accent"), {Kind: yaml.ScalarNode, Tag: "!!str", Value: a.Accent, Style: yaml.DoubleQuotedStyle},
		strNode("scale"), intNode(a.Scale),
		strNode("slider_layout"), strNode(a.SliderLayout),
		strNode("touch"), boolNode(a.Touch),
		strNode("splash"), boolNode(a.Splash),
		strNode("splash_delay"), intNode(a.SplashDelay),
	}}
}

func strNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

func boolNode(v bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
}

func intNode(v int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
}

func floatNode(v float64) *yaml.Node {
	// a whole number is written with one decimal ("2.0"), so yaml shows a plain number, not "!!float 2"
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.ContainsAny(text, ".eE") {
		text += ".0"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: text}
}

// flowSeq makes a flow-style list of strings, e.g. [a, b]
func flowSeq(items []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, s := range items {
		seq.Content = append(seq.Content, strNode(s))
	}
	return seq
}

// modesNode writes the modes list
func modesNode(modes []Mode) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, m := range cleanModes(modes) {
		limits := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, l := range m.Limits {
			limits.Content = append(limits.Content, &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
				strNode("target"), strNode(l.Target), strNode("max"), intNode(l.Max),
			}})
		}
		node := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			strNode("name"), strNode(m.Name),
			strNode("hotkey"), strNode(m.Hotkey),
			strNode("apps"), flowSeq(m.Apps),
			strNode("output"), strNode(m.Output),
			strNode("limits"), limits,
		}}
		if len(m.Sliders) > 0 {
			indexes := []int{}
			for key := range m.Sliders {
				if idx, err := strconv.Atoi(key); err == nil {
					indexes = append(indexes, idx)
				}
			}
			sort.Ints(indexes)
			sliders := &yaml.Node{Kind: yaml.MappingNode}
			for _, idx := range indexes {
				s := m.Sliders[strconv.Itoa(idx)]
				fields := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
				if len(s.Targets) > 0 {
					fields.Content = append(fields.Content, strNode("targets"), flowSeq(s.Targets))
				}
				if s.Name != "" {
					fields.Content = append(fields.Content, strNode("name"), strNode(s.Name))
				}
				sliders.Content = append(sliders.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(idx)}, fields)
			}
			node.Content = append(node.Content, strNode("sliders"), sliders)
		}
		seq.Content = append(seq.Content, node)
	}
	if len(seq.Content) == 0 {
		seq.Style = yaml.FlowStyle
	}
	return seq
}

// audioOutputNode writes the audio_output section
func audioOutputNode(a AudioOutput) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, name := range cleanDeviceNames(a.Devices) {
		seq.Content = append(seq.Content, strNode(name))
	}
	if len(seq.Content) == 0 {
		seq.Style = yaml.FlowStyle
	}
	apps := &yaml.Node{Kind: yaml.MappingNode}
	cleaned := cleanAppDevices(a.AppDevices)
	for _, exe := range sortedAppDeviceKeys(cleaned) {
		apps.Content = append(apps.Content, strNode(exe), strNode(cleaned[exe]))
	}
	if len(apps.Content) == 0 {
		apps.Style = yaml.FlowStyle
	}
	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{strNode("devices"), seq, strNode("app_devices"), apps}}
}

// outputsNode writes the outputs list
func outputsNode(outputs []OutputConfig) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, o := range outputs {
		n := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			strNode("slider"), intNode(o.Slider),
			strNode("type"), strNode(o.Type),
		}}
		add := func(key, val string) {
			if val != "" {
				n.Content = append(n.Content, strNode(key), strNode(val))
			}
		}
		// every field that has a value is written (validation already cleared the ones of other types)
		add("url", o.URL)
		add("method", o.Method)
		add("body", o.Body)
		add("broker", o.Broker)
		add("topic", o.Topic)
		add("username", o.Username)
		add("password", o.Password)
		if o.Retain {
			n.Content = append(n.Content, strNode("retain"), boolNode(true))
		}
		add("host", o.Host)
		add("address", o.Address)
		seq.Content = append(seq.Content, n)
	}
	if len(seq.Content) == 0 {
		seq.Style = yaml.FlowStyle
	}
	return seq
}

// obsNode writes the obs section
func obsNode(o OBSConfig) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		strNode("enabled"), boolNode(o.Enabled),
		strNode("host"), strNode(o.Host),
		strNode("port"), intNode(o.Port),
		strNode("password"), strNode(o.Password),
	}}
}
