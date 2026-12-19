package deej

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// mergeDeejConfig takes the original deej keys from raw YAML text and merges them into cur. other
// settings stay as they are. it returns the merged config and the names of the keys it took
func mergeDeejConfig(cur EditableConfig, raw []byte) (EditableConfig, []string, error) {
	var doc map[string]interface{}
	if err := yaml.Unmarshal(raw, &doc); err != nil || doc == nil {
		return cur, nil, fmt.Errorf("That file is not valid YAML. Choose the config.yaml file of deej.")
	}

	var taken []string

	if v, ok := doc["slider_mapping"]; ok {
		sliders, err := parseDeejSliderMapping(v)
		if err != nil {
			return cur, nil, err
		}
		cur.Sliders = sliders
		taken = append(taken, "slider_mapping")
	}

	if v, ok := doc["invert_sliders"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			return cur, nil, fmt.Errorf("invert_sliders must be true or false.")
		}
		cur.InvertSliders = b
		taken = append(taken, "invert_sliders")
	}

	if v, ok := doc["com_port"]; ok {
		s, isStr := v.(string)
		if !isStr || strings.TrimSpace(s) == "" {
			return cur, nil, fmt.Errorf("com_port must be a name such as COM4.")
		}
		cur.COMPort = strings.TrimSpace(s)
		taken = append(taken, "com_port")
	}

	if v, ok := doc["baud_rate"]; ok {
		n, isInt := v.(int)
		if !isInt || n <= 0 {
			return cur, nil, fmt.Errorf("baud_rate must be a whole number, such as 9600.")
		}
		cur.BaudRate = n
		taken = append(taken, "baud_rate")
	}

	if v, ok := doc["noise_reduction"]; ok {
		s, isStr := v.(string)
		s = strings.ToLower(strings.TrimSpace(s))
		if !isStr || (s != "low" && s != "default" && s != "high") {
			return cur, nil, fmt.Errorf("noise_reduction must be low, default, or high.")
		}
		cur.NoiseReduction = s
		taken = append(taken, "noise_reduction")
	}

	if len(taken) == 0 {
		return cur, nil, fmt.Errorf("That file has no deej settings. It needs slider_mapping, invert_sliders, com_port, baud_rate, or noise_reduction.")
	}
	return cur, taken, nil
}

// parseDeejSliderMapping turns the original slider_mapping (number -> app or list of apps) into the
// list that EditableConfig uses. a number that is not in the file gets an empty slider
func parseDeejSliderMapping(v interface{}) ([][]string, error) {
	// yaml.v3 gives map[string]... for text keys and map[interface{}]... for number keys
	m := map[string]interface{}{}
	switch t := v.(type) {
	case map[string]interface{}:
		m = t
	case map[interface{}]interface{}:
		for k, val := range t {
			m[fmt.Sprint(k)] = val
		}
	case map[int]interface{}:
		for k, val := range t {
			m[strconv.Itoa(k)] = val
		}
	default:
		return nil, fmt.Errorf("slider_mapping must be a list of slider numbers with apps.")
	}
	if len(m) == 0 {
		return nil, fmt.Errorf("slider_mapping has no sliders.")
	}

	byIndex := map[int][]string{}
	maxIdx := -1
	for key, val := range m {
		idx, err := strconv.Atoi(strings.TrimSpace(key))
		if err != nil || idx < 0 || idx > 63 {
			return nil, fmt.Errorf("Slider number %q is not valid. Use a number from 0 to 63.", key)
		}

		var targets []string
		switch t := val.(type) {
		case string:
			targets = []string{t}
		case []interface{}:
			for _, item := range t {
				s, isStr := item.(string)
				if !isStr {
					return nil, fmt.Errorf("Slider %d has an app name that is not text.", idx)
				}
				targets = append(targets, s)
			}
		default:
			return nil, fmt.Errorf("Slider %d needs an app name or a list of app names.", idx)
		}
		for i, s := range targets {
			targets[i] = strings.TrimSpace(s)
			if targets[i] == "" {
				return nil, fmt.Errorf("Slider %d has an empty app name.", idx)
			}
		}
		if len(targets) == 0 {
			return nil, fmt.Errorf("Slider %d has no app name.", idx)
		}

		byIndex[idx] = targets
		if idx > maxIdx {
			maxIdx = idx
		}
	}

	keys := make([]int, 0, len(byIndex))
	for k := range byIndex {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	sliders := make([][]string, maxIdx+1)
	for i := range sliders {
		sliders[i] = []string{}
	}
	for _, k := range keys {
		sliders[k] = byIndex[k]
	}
	return sliders, nil
}
