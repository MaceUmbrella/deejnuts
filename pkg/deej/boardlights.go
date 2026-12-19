package deej

import (
	"fmt"
	"strings"
	"time"
)

// Board lights (1.6.0): the new board program listens for short text lines from deej:
//   L<0-3>    lights: 0 = normal, 1 = off, 2 = show modes (the L light blinks), 3 = activity
//   B<1-9>    blink the L light n times (mode 2 only)
//   P<0|1>    paused off/on (mode 2: the L light blinks slowly while paused)
// An older board program ignores these lines.

const (
	boardLightsNormal = "normal"
	boardLightsOff    = "off"
	boardLightsModes  = "modes"
	// activity: the TX and RX lights flash with all data (the old behaviour)
	boardLightsActivity = "activity"

	// Uno and Nano boards reset when the port opens, so wait before the first command
	boardLightsConnectDelay = 1500 * time.Millisecond
	boardWriteTimeout       = 500 * time.Millisecond
)

func validBoardLights(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", boardLightsNormal, boardLightsOff, boardLightsModes, boardLightsActivity:
		return true
	}
	return false
}

// normalizeBoardLights turns any value into normal, off, modes or activity (unknown = normal)
func normalizeBoardLights(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == boardLightsOff || s == boardLightsModes || s == boardLightsActivity {
		return s
	}
	return boardLightsNormal
}

// boardLightCommands gives the command lines that put the board in the state for mode and paused
func boardLightCommands(mode string, paused bool) []string {
	switch normalizeBoardLights(mode) {
	case boardLightsOff:
		return []string{"L1", "P0"}
	case boardLightsModes:
		p := "P0"
		if paused {
			p = "P1"
		}
		return []string{"L2", p}
	case boardLightsActivity:
		return []string{"L3", "P0"}
	}
	return []string{"L0", "P0"}
}

// blinkCount is how many times the L light blinks for a zone: Default (0) 1, first mode 2, ... at most 9
func blinkCount(zone int) int {
	n := zone + 1
	if n < 1 {
		n = 1
	}
	if n > 9 {
		n = 9
	}
	return n
}

// zoneOf gives the zone of a mode: Default is 0, then the modes in list order
func (mm *modeManager) zoneOf(name string) int {
	for i, m := range mm.configModes() {
		if strings.EqualFold(m.Name, name) {
			return i + 1
		}
	}
	return 0
}

// SendCommand writes one command line to the board. It does nothing when no board is connected
// (or the port is paused for flashing) and never waits longer than boardWriteTimeout
func (sio *SerialIO) SendCommand(line string) {
	sio.SendCommands(line)
}

// SendCommands writes several command lines in one write
func (sio *SerialIO) SendCommands(lines ...string) {
	if sio == nil || len(lines) == 0 {
		return
	}
	sio.stateLock.Lock()
	paused := sio.paused
	sio.stateLock.Unlock()

	sio.writeLock.Lock()
	conn := sio.conn
	if paused || !sio.connected || conn == nil {
		sio.writeLock.Unlock()
		return
	}
	if sio.writeBusy {
		sio.writeLock.Unlock()
		sio.logger.Debug("Board write still in progress, command skipped")
		return
	}
	data := []byte(strings.Join(lines, "\n") + "\n")
	sio.writeBusy = true
	done := make(chan error, 1)
	go func() {
		defer recoverCrash()
		_, err := conn.Write(data)
		done <- err
	}()
	var err error
	select {
	case err = <-done:
		sio.writeBusy = false
	case <-time.After(boardWriteTimeout):
		err = fmt.Errorf("write timed out")
		// the write may still run: block new sends until it ends
		go func() {
			defer recoverCrash()
			<-done
			sio.writeLock.Lock()
			sio.writeBusy = false
			sio.writeLock.Unlock()
		}()
	}
	sio.writeLock.Unlock()
	if err != nil {
		sio.logger.Debugw("Could not send a command to the board", "error", err)
	}
}

func (d *Deej) boardLightsMode() string {
	if d == nil || d.config == nil {
		return boardLightsNormal
	}
	return normalizeBoardLights(d.config.BoardLights)
}

// sendBoardLightsAfter sends the full state after a (re)connect
func (d *Deej) sendBoardLightsAfter(delay time.Duration) {
	defer recoverCrash()
	time.Sleep(delay)
	if d.serial == nil {
		return
	}
	mode := d.boardLightsMode()
	d.serial.lightsLock.Lock()
	d.serial.lightsSent = mode
	d.serial.lightsLock.Unlock()
	d.serial.SendCommands(boardLightCommands(mode, d.Paused())...)
}

// syncBoardLights sends the state when board_lights changed (config reload)
func (d *Deej) syncBoardLights() {
	if d.serial == nil {
		return
	}
	mode := d.boardLightsMode()
	d.serial.lightsLock.Lock()
	same := d.serial.lightsSent == mode
	d.serial.lightsSent = mode
	d.serial.lightsLock.Unlock()
	if same {
		return
	}
	d.serial.SendCommands(boardLightCommands(mode, d.Paused())...)
}

// sendBoardPause tells the board about pause (only needed in modes)
func (d *Deej) sendBoardPause() {
	if d.serial == nil || d.boardLightsMode() != boardLightsModes {
		return
	}
	p := "P0"
	if d.Paused() {
		p = "P1"
	}
	go func() {
		defer recoverCrash()
		d.serial.SendCommand(p)
	}()
}

// sendBoardBlink makes the L light blink for a mode switch (only in modes)
func (d *Deej) sendBoardBlink(zone int) {
	if d.serial == nil || d.boardLightsMode() != boardLightsModes {
		return
	}
	d.serial.SendCommand(fmt.Sprintf("B%d", blinkCount(zone)))
}
