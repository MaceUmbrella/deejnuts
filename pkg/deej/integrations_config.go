package deej

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Config for the "other apps" features: sliders that send their value to other programs (outputs),
// and the OBS link. Passwords are stored in config.yaml as plain text.

const (
	outputTypeHTTP = "http"
	outputTypeMQTT = "mqtt"
	outputTypeOSC  = "osc"

	configKeyOutputs = "outputs"
	configKeyOBS     = "obs"

	maxOutputs = 32

	defaultOBSHost = "127.0.0.1"
	defaultOBSPort = 4455
)

// OutputConfig is one "send slider values" entry. Only the fields of its type are used
type OutputConfig struct {
	Slider int    `json:"slider" yaml:"slider"`
	Type   string `json:"type" yaml:"type"`

	// http
	URL    string `json:"url,omitempty" yaml:"url,omitempty"`
	Method string `json:"method,omitempty" yaml:"method,omitempty"`
	Body   string `json:"body,omitempty" yaml:"body,omitempty"`

	// mqtt
	Broker   string `json:"broker,omitempty" yaml:"broker,omitempty"` // host:port
	Topic    string `json:"topic,omitempty" yaml:"topic,omitempty"`
	Username string `json:"username,omitempty" yaml:"username,omitempty"`
	Password string `json:"password,omitempty" yaml:"password,omitempty"`
	Retain   bool   `json:"retain,omitempty" yaml:"retain,omitempty"`

	// osc
	Host    string `json:"host,omitempty" yaml:"host,omitempty"` // host:port (UDP)
	Address string `json:"address,omitempty" yaml:"address,omitempty"`
}

// OBSConfig is the link to OBS Studio (obs-websocket 5)
type OBSConfig struct {
	Enabled  bool   `json:"enabled" yaml:"enabled"`
	Host     string `json:"host" yaml:"host"`
	Port     int    `json:"port" yaml:"port"`
	Password string `json:"password" yaml:"password"`
}

func defaultOBSConfig() OBSConfig {
	return OBSConfig{Host: defaultOBSHost, Port: defaultOBSPort}
}

func (o OBSConfig) addr() string {
	return net.JoinHostPort(o.Host, strconv.Itoa(o.Port))
}

func toBool(v interface{}) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(strings.TrimSpace(t), "true")
	}
	return false
}

// parseOutputs reads the "outputs" value of the config (a list of maps). Entries that cannot
// work (no valid type or slider) are dropped; the rest are cleaned but not validated
func parseOutputs(raw interface{}) []OutputConfig {
	out := []OutputConfig{}
	list, ok := raw.([]interface{})
	if !ok {
		return out
	}
	for _, item := range list {
		m := asMap(item)
		if m == nil {
			continue
		}
		slider, ok := asFloat(m["slider"])
		if !ok || slider < 0 || slider >= maxSliders {
			continue
		}
		o := OutputConfig{
			Slider:   int(slider),
			Type:     strings.ToLower(strings.TrimSpace(toString(m["type"]))),
			URL:      strings.TrimSpace(toString(m["url"])),
			Method:   strings.ToUpper(strings.TrimSpace(toString(m["method"]))),
			Body:     toString(m["body"]),
			Broker:   strings.TrimSpace(toString(m["broker"])),
			Topic:    strings.TrimSpace(toString(m["topic"])),
			Username: toString(m["username"]),
			Password: toString(m["password"]),
			Retain:   toBool(m["retain"]),
			Host:     strings.TrimSpace(toString(m["host"])),
			Address:  strings.TrimSpace(toString(m["address"])),
		}
		switch o.Type {
		case outputTypeHTTP, outputTypeMQTT, outputTypeOSC:
		default:
			continue
		}
		out = append(out, o)
	}
	return out
}

// parseOBS reads the "obs" section
func parseOBS(raw interface{}) OBSConfig {
	cfg := defaultOBSConfig()
	m := asMap(raw)
	if m == nil {
		return cfg
	}
	cfg.Enabled = toBool(m["enabled"])
	if h := strings.TrimSpace(toString(m["host"])); h != "" {
		cfg.Host = h
	}
	if p, ok := asFloat(m["port"]); ok && p >= 1 && p <= 65535 {
		cfg.Port = int(p)
	}
	cfg.Password = toString(m["password"])
	return cfg
}

// validHostPort tells if s is "host:port" with a port from 1 to 65535
func validHostPort(s string) bool {
	host, port, err := net.SplitHostPort(strings.TrimSpace(s))
	if err != nil || host == "" {
		return false
	}
	p, err := strconv.Atoi(port)
	return err == nil && p >= 1 && p <= 65535
}

// validateOutputs checks the outputs from the settings window and cleans them
func validateOutputs(ec *EditableConfig) error {
	if len(ec.Outputs) > maxOutputs {
		return fmt.Errorf("There can be at most %d outputs.", maxOutputs)
	}
	clean := make([]OutputConfig, 0, len(ec.Outputs))
	for i, o := range ec.Outputs {
		o, err := validateOutput(o, len(ec.Sliders), fmt.Sprintf("Output %d: ", i+1))
		if err != nil {
			return err
		}
		clean = append(clean, o)
	}
	ec.Outputs = clean
	return nil
}

// filterOutputsOnLoad runs the same checks on outputs read from config.yaml. An output that is
// not valid is dropped with one warning; the valid ones stay
func filterOutputsOnLoad(list []OutputConfig, logf func(msg string, kv ...interface{})) []OutputConfig {
	out := make([]OutputConfig, 0, len(list))
	for i, o := range list {
		if len(out) >= maxOutputs {
			if logf != nil {
				logf("Ignoring outputs in config.yaml: there can be at most "+strconv.Itoa(maxOutputs), "output", i+1)
			}
			break
		}
		v, err := validateOutput(o, maxSliders, "")
		if err != nil {
			if logf != nil {
				logf("Ignoring an output in config.yaml that is not valid", "output", i+1, "reason", err.Error())
			}
			continue
		}
		out = append(out, v)
	}
	return out
}

// validateOutput checks and cleans one output. row is put before an error text
func validateOutput(o OutputConfig, sliderCount int, row string) (OutputConfig, error) {
	{
		if o.Slider < 0 || o.Slider >= sliderCount {
			return o, fmt.Errorf("%sthe slider number is not valid.", row)
		}
		o.Type = strings.ToLower(strings.TrimSpace(o.Type))
		switch o.Type {
		case outputTypeHTTP:
			o.URL = strings.TrimSpace(o.URL)
			u, err := url.Parse(strings.NewReplacer("{value01}", "0", "{value}", "0").Replace(o.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return o, fmt.Errorf("%sthe address must start with http:// or https://.", row)
			}
			o.Method = strings.ToUpper(strings.TrimSpace(o.Method))
			if o.Method == "" {
				o.Method = "GET"
			}
			if o.Method != "GET" && o.Method != "POST" {
				return o, fmt.Errorf("%sthe method must be GET or POST.", row)
			}
			o.Broker, o.Topic, o.Username, o.Password, o.Retain, o.Host, o.Address = "", "", "", "", false, "", ""
		case outputTypeMQTT:
			o.Broker = strings.TrimSpace(o.Broker)
			if !validHostPort(o.Broker) {
				return o, fmt.Errorf("%sthe broker must be host:port, with a port from 1 to 65535.", row)
			}
			o.Topic = strings.TrimSpace(o.Topic)
			if o.Topic == "" || strings.ContainsAny(o.Topic, "+#\x00") {
				return o, fmt.Errorf("%senter a topic without + or # characters.", row)
			}
			if len(o.Topic) > mqttMaxString {
				return o, fmt.Errorf("%sthe topic is too long.", row)
			}
			o.URL, o.Method, o.Body, o.Host, o.Address = "", "", "", "", ""
		case outputTypeOSC:
			o.Host = strings.TrimSpace(o.Host)
			if !validHostPort(o.Host) {
				return o, fmt.Errorf("%sthe host must be host:port, with a port from 1 to 65535.", row)
			}
			o.Address = strings.TrimSpace(o.Address)
			if !strings.HasPrefix(o.Address, "/") || len(o.Address) < 2 || strings.ContainsAny(o.Address, " \x00") {
				return o, fmt.Errorf("%sthe address must start with / (for example /deej/slider/0).", row)
			}
			o.URL, o.Method, o.Body, o.Broker, o.Topic, o.Username, o.Password, o.Retain = "", "", "", "", "", "", "", false
		default:
			return o, fmt.Errorf("%schoose http, mqtt or osc.", row)
		}
	}
	return o, nil
}

// validateOBS checks the OBS section from the settings window
func validateOBS(ec *EditableConfig) error {
	return validateOBSConfig(&ec.OBS)
}

func validateOBSConfig(c *OBSConfig) error {
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		c.Host = defaultOBSHost
	}
	if strings.ContainsAny(c.Host, " /\\@") {
		return fmt.Errorf("The OBS host is not valid.")
	}
	if c.Port == 0 {
		c.Port = defaultOBSPort
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("The OBS port must be from 1 to 65535.")
	}
	return nil
}

// ---------- slider targets for other apps ----------

const (
	extOBS = "obs"
	extVM  = "vm"

	vmMaxIndex = 7
)

// extTarget is a slider target that belongs to another program: "obs:<input>", "vm:strip<N>", "vm:bus<N>"
type extTarget struct {
	Kind string // extOBS or extVM
	Name string // OBS input name, or "Strip" / "Bus" for Voicemeeter
	Idx  int    // Voicemeeter strip or bus number, 0-7
}

// parseExtTarget tells if a slider target belongs to OBS or Voicemeeter. OBS names keep their case
func parseExtTarget(target string) (extTarget, bool) {
	t := strings.TrimSpace(target)
	lower := strings.ToLower(t)
	switch {
	case strings.HasPrefix(lower, "obs:"):
		name := strings.TrimSpace(t[4:])
		if name == "" {
			return extTarget{}, false
		}
		return extTarget{Kind: extOBS, Name: name}, true
	case strings.HasPrefix(lower, "vm:"):
		rest := lower[3:]
		for _, kind := range []struct{ prefix, name string }{{"strip", "Strip"}, {"bus", "Bus"}} {
			if strings.HasPrefix(rest, kind.prefix) {
				n, err := strconv.Atoi(rest[len(kind.prefix):])
				if err != nil || n < 0 || n > vmMaxIndex || strconv.Itoa(n) != rest[len(kind.prefix):] {
					return extTarget{}, false
				}
				return extTarget{Kind: extVM, Name: kind.name, Idx: n}, true
			}
		}
	}
	return extTarget{}, false
}

// vmParam is the Voicemeeter gain parameter of a target, e.g. "Strip[0].Gain"
func (t extTarget) vmParam() string {
	return fmt.Sprintf("%s[%d].Gain", t.Name, t.Idx)
}

// vmGainDB maps a slider position (0..1) to Voicemeeter gain in dB.
// 0 to 75 percent: -60 dB to 0 dB (straight line). 75 to 100 percent: 0 dB to +12 dB.
// So 0 dB is at three quarters of the slider, which is the unity point on a Voicemeeter fader.
func vmGainDB(v float32) float32 {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	if v <= 0.75 {
		return -60 + v/0.75*60
	}
	return (v - 0.75) / 0.25 * 12
}
