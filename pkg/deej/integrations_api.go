package deej

import "net/http"

// startIntegrations starts the outputs, OBS and Voicemeeter, and follows config changes
func (d *Deej) startIntegrations() {
	d.integ.apply(d.config.Outputs, d.config.OBS)
	reloaded := d.config.ReloadSignal()
	go func() {
		defer recoverCrash()
		for range reloaded {
			d.integ.apply(d.config.Outputs, d.config.OBS)
		}
	}()
}

// GET /api/integrations
func (s *settingsServer) handleIntegrations(r *http.Request) (interface{}, error) {
	return s.deej.integ.Status(), nil
}

type obsInputsResponse struct {
	Connected bool     `json:"connected"`
	Inputs    []string `json:"inputs"`
}

// GET /api/obs/inputs
func (s *settingsServer) handleOBSInputs(r *http.Request) (interface{}, error) {
	inputs, ok := s.deej.integ.OBSInputs()
	return obsInputsResponse{Connected: ok, Inputs: inputs}, nil
}
