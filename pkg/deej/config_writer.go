package deej

import (
	_ "embed"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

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
	AutoReconnect          bool        `json:"autoReconnect"`
	SessionRefreshInterval int         `json:"sessionRefreshInterval"`
	Automations            Automations `json:"automations"`
}

// comments written above keys that the original config.yaml doesn't have yet
var newKeyComments = map[string]string{
	configKeyAutoReconnect:  "keep trying to connect when the board is missing or gets unplugged",
	configKeySessionRefresh: "re-scan audio sessions every this many seconds, so newly opened apps are picked up (0 = off)",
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
		Automations:    defaultAutomations(),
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
		SessionRefreshInterval: cc.SessionRefreshInterval,
		Automations:            cc.Automations,
	}

	if ec.NoiseReduction == "" {
		ec.NoiseReduction = "default"
	}

	userMapping := cc.userConfig.GetStringMapStringSlice(configKeySliderMapping)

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
	if os.IsNotExist(err) {
		raw = defaultConfigTemplate
	} else if err != nil {
		return fmt.Errorf("read config: %w", err)
	}

	out, err := applyEditableConfig(raw, ec)
	if err != nil {
		return err
	}

	// write in place (not via rename) so the file watcher sees a write event
	if err := os.WriteFile(userConfigFilepath, out, 0644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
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
	setMappingValue(root, configKeyAutoReconnect, boolNode(ec.AutoReconnect))
	setMappingValue(root, configKeySessionRefresh, intNode(ec.SessionRefreshInterval))
	setMappingValue(root, configKeyAutomations, automationsNode(ec.Automations))

	var sb strings.Builder
	enc := yaml.NewEncoder(&sb)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	enc.Close()

	return []byte(spaceOutSections(sb.String())), nil
}

// yaml.v3 drops blank lines, so put one back before every top-level comment block
func spaceOutSections(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines)+8)

	for i, line := range lines {
		if i > 0 && strings.HasPrefix(line, "#") && !strings.HasPrefix(lines[i-1], "#") && lines[i-1] != "" {
			out = append(out, "")
		}
		out = append(out, line)
	}

	return strings.Join(out, "\n")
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
		strNode("volume_overlay"), boolNode(a.VolumeOverlay))

	return node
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
