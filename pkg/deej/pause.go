package deej

// Paused reports whether deej is ignoring slider moves (paused, or in testing mode)
func (d *Deej) Paused() bool {
	return d.paused.Load() || d.testing.Load()
}

// Testing reports whether testing mode is on: the board is read and checked, but no volume changes
func (d *Deej) Testing() bool {
	return d.testing.Load()
}

// SetTesting turns testing mode on or off
func (d *Deej) SetTesting(on bool) {
	if d.testing.Swap(on) == on {
		return
	}
	d.logger.Infow("Testing mode changed", "on", on)
	if !on && !d.paused.Load() {
		d.serial.ReapplyAll()
		d.modes.EnforceAsync()
	}
	d.sendBoardPause()
}

// SetPaused turns volume control off or back on. turning it back on brings every app to its
// slider's position, smoothly if that's enabled
func (d *Deej) SetPaused(paused bool) {
	if d.paused.Swap(paused) == paused {
		return
	}

	d.logger.Infow("Volume control paused state changed", "paused", paused)
	if !paused && !d.testing.Load() {
		d.serial.ReapplyAll()
		d.modes.EnforceAsync()
	}

	d.sendBoardPause()

	if d.onPauseChanged != nil {
		d.onPauseChanged(paused)
	}
}
