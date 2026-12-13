package deej

import (
	"fmt"
	"math"
	"time"
)

// board health: the serial reader feeds these counters, and the settings window shows a summary
// with plain-language warnings (garbled readings, flaky cable, noisy sliders)

const healthWindow = 32 // readings per slider used to estimate noise

type boardHealth struct {
	goodLines, badLines   int // since the last reset
	recentGood, recentBad int // rolling, for the garbled-readings warning
	rateCount             int
	quietCount            int // lines in the rate window that repeat the line before
	rateStarted           time.Time
	linesPerSecond        float64
	quietShare            float64 // part of the last window's lines that were repeats, 0..1
	lastRaw               []int
	disconnects           []time.Time
	connectedAt           time.Time

	windows [][]int   // recent raw readings per slider
	noise   []float64 // estimated jitter per slider while untouched, 0..1
}

// HealthReport is what the settings window shows
type HealthReport struct {
	LinesPerSecond   float64   `json:"linesPerSecond"`
	GoodLines        int       `json:"goodLines"`
	BadLines         int       `json:"badLines"`
	DisconnectsHour  int       `json:"disconnectsHour"`
	ConnectedSeconds int       `json:"connectedSeconds"`
	Noise            []float64 `json:"noise"` // per slider, percent
	Raw              []int     `json:"raw"`   // latest raw readings, 0-1023
	Warnings         []string  `json:"warnings"`
}

// called with stateLock held
func (h *boardHealth) recordLine(ok bool, raw []int) {
	now := time.Now()

	if ok {
		h.goodLines++
		h.recentGood++
	} else {
		h.badLines++
		h.recentBad++
	}
	if h.recentGood+h.recentBad > 400 {
		h.recentGood /= 2
		h.recentBad /= 2
	}

	h.rateCount++
	if ok && repeatsLine(h.lastRaw, raw) {
		h.quietCount++
	}
	if ok {
		h.lastRaw = append(h.lastRaw[:0], raw...)
	}
	if h.rateStarted.IsZero() {
		h.rateStarted = now
	}
	if elapsed := now.Sub(h.rateStarted); elapsed >= time.Second {
		h.linesPerSecond = float64(h.rateCount) / elapsed.Seconds()
		h.quietShare = float64(h.quietCount) / float64(h.rateCount)
		h.rateCount = 0
		h.quietCount = 0
		h.rateStarted = now
	}

	if !ok {
		return
	}

	if len(h.windows) != len(raw) {
		h.windows = make([][]int, len(raw))
		h.noise = make([]float64, len(raw))
	}

	for i, v := range raw {
		h.windows[i] = append(h.windows[i], v)
		if len(h.windows[i]) < healthWindow {
			continue
		}

		lo, hi := v, v
		for _, x := range h.windows[i] {
			if x < lo {
				lo = x
			}
			if x > hi {
				hi = x
			}
		}
		h.windows[i] = h.windows[i][:0]

		// a window that moved less than ~5% is the slider sitting still: its spread is noise
		spread := float64(hi-lo) / 1023
		if spread <= 0.05 {
			h.noise[i] = h.noise[i]*0.7 + spread*0.3
		}
	}
}

// quietStep is how far a reading may differ from the line before and still count as a repeat.
// the deej firmware sends a line when a slider moves 4 steps; at rest it sends a heartbeat once
// a second, with small ADC noise
const quietStep = 8

// repeatsLine says if a line has (almost) the same readings as the line before
func repeatsLine(prev, raw []int) bool {
	if len(prev) != len(raw) || len(raw) == 0 {
		return false
	}
	for i := range raw {
		d := raw[i] - prev[i]
		if d < -quietStep || d > quietStep {
			return false
		}
	}
	return true
}

// sendsSlowly says if the board sends too few lines while its readings change. a board that
// sends only when a slider moves (the deej nuts firmware since 2.1) sends one repeat line a
// second at rest: that is not slow
func sendsSlowly(linesPerSecond, quietShare float64) bool {
	return linesPerSecond > 0 && linesPerSecond < 5 && quietShare < 0.5
}

// called with stateLock held
func (h *boardHealth) recordConnect() {
	h.connectedAt = time.Now()
}

// called with stateLock held
func (h *boardHealth) recordDisconnect() {
	h.disconnects = append(h.disconnects, time.Now())
	if len(h.disconnects) > 50 {
		h.disconnects = h.disconnects[len(h.disconnects)-50:]
	}
}

// Health returns the board health summary
func (sio *SerialIO) Health() HealthReport {
	sio.stateLock.Lock()
	defer sio.stateLock.Unlock()

	h := &sio.health
	report := HealthReport{
		LinesPerSecond: h.linesPerSecond,
		GoodLines:      h.goodLines,
		BadLines:       h.badLines,
		Warnings:       []string{},
	}

	receiving := time.Since(sio.lastLineAt) < 2*time.Second
	if !receiving {
		report.LinesPerSecond = 0
	}

	for _, t := range h.disconnects {
		if time.Since(t) < time.Hour {
			report.DisconnectsHour++
		}
	}

	if sio.connected && !h.connectedAt.IsZero() {
		report.ConnectedSeconds = int(time.Since(h.connectedAt).Seconds())
	}

	for _, v := range sio.liveValues {
		report.Raw = append(report.Raw, int(v*1023+0.5))
	}
	for _, n := range h.noise {
		report.Noise = append(report.Noise, math.Round(n*10000)/100) // 2 decimals; the average decays to tiny floats
	}

	// plain-language warnings
	if sio.connected && !receiving && report.ConnectedSeconds > 4 {
		report.Warnings = append(report.Warnings,
			"The board is connected, but it sends no slider data. Make sure that the board has the deej sketch and that the baud rates are the same.")
	}
	if total := h.recentGood + h.recentBad; total >= 50 && h.recentBad*100/total >= 5 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d%% of recent readings were garbled. Check the baud rate, or try another USB cable or port.", h.recentBad*100/total))
	}
	if report.DisconnectsHour >= 3 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"The board disconnected %d times in the last hour. Usually, the cause is a loose USB cable or a USB hub that saves power.", report.DisconnectsHour))
	}
	if receiving && sendsSlowly(report.LinesPerSecond, h.quietShare) {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"The board sends data slowly (%.0f times per second). The sliders can respond late. Make the delay in the sketch shorter.", report.LinesPerSecond))
	}
	for i, n := range report.Noise {
		if n >= 1.5 {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"Slider %d moves by approximately %.0f%% when nobody touches it. Set noise reduction to high, or examine its wires.", i+1, n+0.5))
		}
	}

	return report
}
