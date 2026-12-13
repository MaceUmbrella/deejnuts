package deej

// newBoardPorts returns the names of likely board ports that are not in seen yet, and adds them
// to seen. it never opens a port
func newBoardPorts(seen map[string]bool, ports []PortInfo) []string {
	found := []string{}
	for _, p := range ports {
		if p.Likely && !seen[p.Name] {
			seen[p.Name] = true
			found = append(found, p.Name)
		}
	}
	return found
}

// watchForBoard tells the user when a board is plugged in while no_board is on. it does nothing
// when no_board is off. ports that are already there when no_board turns on do not show a message,
// and each port shows one message per run. it only lists ports, it never opens one
func (d *Deej) watchForBoard() {
	reload := d.config.ReloadSignal()

	go func() {
		defer d.recoverFromPanic()

		seen := map[string]bool{}
		watching := false
		for {
			// no_board is off: sleep until a config reload turns it on. nothing else wakes the loop
			for !d.config.NoBoard {
				watching = false
				<-reload
			}

			// no_board is on: look at the ports on each trigger, until a reload turns it off
			trigger, stop := boardWatchTrigger()
			for d.config.NoBoard {
				select {
				case <-trigger:
					d.lookForBoard(seen, &watching)
				case <-reload:
				}
			}
			stop()
			watching = false
		}
	}()
}

// lookForBoard lists the ports once. watching is false on the first look since no_board turned on
func (d *Deej) lookForBoard(seen map[string]bool, watching *bool) {
	ports, err := ListSerialPorts()
	if err != nil {
		return
	}

	if !*watching {
		// first look since no_board turned on: what is plugged in now is not news
		*watching = true
		newBoardPorts(seen, ports)
		return
	}

	if len(newBoardPorts(seen, ports)) > 0 {
		d.logger.Infow("A board was plugged in while no board mode is on")
		d.notifier.Notify("A board is connected", "To use it, open Settings > Board and select Use my board.")
	}
}
