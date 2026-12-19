package deej

import (
	"reflect"
	"sync"
	"time"

	"go.uber.org/zap"
)

// integrations connects slider moves to other programs: "send slider values" outputs, OBS and Voicemeeter.
// Nothing here blocks the slider path: every target has its own goroutine with a latest-value slot.
type integrations struct {
	logger *zap.SugaredLogger

	lock     sync.Mutex
	outCfg   []OutputConfig
	outputs  []*outputRunner
	obsCfg   OBSConfig
	obs      *obsClient
	vm       voicemeeterRemote
	stopped  bool
	interval time.Duration
}

func newIntegrations(logger *zap.SugaredLogger) *integrations {
	return &integrations{logger: logger.Named("integrations"), interval: outputInterval}
}

// apply starts, restarts or stops the parts whose settings changed
func (g *integrations) apply(outputs []OutputConfig, obs OBSConfig) {
	g.lock.Lock()
	if g.stopped {
		g.lock.Unlock()
		return
	}

	var oldOutputs []*outputRunner
	if !reflect.DeepEqual(outputs, g.outCfg) || (g.outputs == nil && len(outputs) > 0) {
		oldOutputs = g.outputs
		g.outCfg = append([]OutputConfig(nil), outputs...)
		g.outputs = make([]*outputRunner, len(outputs))
		for i, cfg := range outputs {
			i, cfg := i, cfg
			g.outputs[i] = newOutputRunner(cfg, g.interval, func(kind string, err error) {
				if err != nil {
					g.logger.Warnw("Sending a slider value failed", "output", i+1, "type", kind, "error", err)
				} else {
					g.logger.Infow("Sending slider values works", "output", i+1, "type", kind)
				}
			})
		}
	}

	var oldOBS *obsClient
	if obs != g.obsCfg || (obs.Enabled && g.obs == nil) {
		oldOBS = g.obs
		g.obs = nil
		g.obsCfg = obs
		if obs.Enabled {
			g.obs = newOBSClient(obs, func(msg string, err error) {
				if err != nil {
					g.logger.Warnw(msg, "error", err)
				} else {
					g.logger.Infow("OBS", "status", msg)
				}
			})
		}
	}
	g.lock.Unlock()

	// stop old workers outside the lock: they wait for goroutines to end
	for _, r := range oldOutputs {
		r.close()
	}
	if oldOBS != nil {
		oldOBS.Close()
	}
}

// sliderMoved sends the value of a slider to its outputs. v is 0..1
func (g *integrations) sliderMoved(slider int, v float32) {
	if g == nil {
		return
	}
	g.lock.Lock()
	defer g.lock.Unlock()
	for i, cfg := range g.outCfg {
		if cfg.Slider == slider && i < len(g.outputs) {
			g.outputs[i].submit(v)
		}
	}
}

// setExternal sets the volume of an OBS input or a Voicemeeter strip or bus. v is 0..1
func (g *integrations) setExternal(t extTarget, v float32) {
	if g == nil {
		return
	}
	switch t.Kind {
	case extOBS:
		g.lock.Lock()
		o := g.obs
		g.lock.Unlock()
		if o != nil {
			o.SetInputVolume(t.Name, v)
		}
	case extVM:
		g.lock.Lock()
		if g.vm == nil && !g.stopped {
			g.vm = newVMThrottled(newVoicemeeter(func(msg string, err error) { g.logger.Infow("Voicemeeter", "status", msg) }), vmSendEvery)
		}
		vm := g.vm
		g.lock.Unlock()
		if vm != nil {
			vm.SetGain(t, v)
		}
	}
}

// OBSInputs lists the OBS inputs. connected is false when OBS is not reachable
func (g *integrations) OBSInputs() (inputs []string, connected bool) {
	g.lock.Lock()
	o := g.obs
	g.lock.Unlock()
	if o == nil {
		return []string{}, false
	}
	if ok, _ := o.Status(); !ok {
		return []string{}, false
	}
	names, err := o.Inputs()
	if err != nil {
		return []string{}, false
	}
	return names, true
}

// IntegrationStatus is what GET /api/integrations answers
type IntegrationStatus struct {
	OBS struct {
		Enabled   bool   `json:"enabled"`
		Connected bool   `json:"connected"`
		Text      string `json:"text"`
	} `json:"obs"`
	Voicemeeter struct {
		Supported bool   `json:"supported"`
		Installed bool   `json:"installed"`
		Text      string `json:"text"`
	} `json:"voicemeeter"`
	Outputs []OutputStatus `json:"outputs"`
}

func (g *integrations) Status() IntegrationStatus {
	var st IntegrationStatus
	st.Outputs = []OutputStatus{}
	g.lock.Lock()
	o := g.obs
	st.OBS.Enabled = g.obsCfg.Enabled
	for i, cfg := range g.outCfg {
		s := OutputStatus{Index: i, Slider: cfg.Slider, Type: cfg.Type, State: "idle"}
		if i < len(g.outputs) {
			s.State, s.Message = g.outputs[i].status()
		}
		st.Outputs = append(st.Outputs, s)
	}
	if g.vm == nil && !g.stopped {
		g.vm = newVMThrottled(newVoicemeeter(func(msg string, err error) { g.logger.Infow("Voicemeeter", "status", msg) }), vmSendEvery)
	}
	vm := g.vm
	g.lock.Unlock()

	switch {
	case o != nil:
		st.OBS.Connected, st.OBS.Text = o.Status()
	case st.OBS.Enabled:
		st.OBS.Text = "Not connected"
	default:
		st.OBS.Text = "Off"
	}

	if vm != nil {
		st.Voicemeeter.Installed, st.Voicemeeter.Text = vm.Status()
	}
	st.Voicemeeter.Supported = vmSupported
	return st
}

func (g *integrations) stop() {
	g.lock.Lock()
	g.stopped = true
	outs, o, vm := g.outputs, g.obs, g.vm
	g.outputs, g.obs, g.vm = nil, nil, nil
	g.lock.Unlock()
	for _, r := range outs {
		r.close()
	}
	if o != nil {
		o.Close()
	}
	if vm != nil {
		vm.Close()
	}
}
