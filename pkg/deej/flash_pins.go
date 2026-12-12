package deej

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// slider pins. the deej firmware keeps its analog pins in a table of 6 ints
// (const int analogInputs[6] = {A0..A5}) that the start code copies from flash to RAM. the
// string "|" (the value separator) comes right after it. deej finds that table in the image and
// writes the pins the user chose. a board that was built with other pins (the owner's Micro
// uses A0 A1 A2 A3 A7) then keeps working after a flash.
//
// pins are analog numbers: 0 = A0. in the program the table holds Arduino pin numbers:
// A0 = 18 on the ATmega32u4 (Micro, Leonardo), A0 = 14 on the ATmega328P (Uno, Nano)

// firmwarePinSlots is the size of the pin table in the deej firmware
const firmwarePinSlots = 6

// errPinsDiffer stops a job whose pins differ from the pins of the program on the board
var errPinsDiffer = errors.New("pins differ")

// pinsDifferError says which pins the program on the board uses
type pinsDifferError struct {
	board, chosen []int
}

func (e *pinsDifferError) Error() string {
	return fmt.Sprintf("The program on your board reads the sliders on %s. You chose %s. deej wrote nothing. Select the pins and start again.",
		pinNames(e.board), pinNames(e.chosen))
}

func (e *pinsDifferError) Unwrap() error { return errPinsDiffer }

func pinNames(pins []int) string {
	names := make([]string, len(pins))
	for i, p := range pins {
		names[i] = fmt.Sprintf("A%d", p)
	}
	return strings.Join(names, ", ")
}

// defaultPins is A0 to A(n-1)
func defaultPins(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// checkPins checks the pins of a request. empty pins mean the default pins
func checkPins(b flashBoard, sliders int, pins []int) ([]int, error) {
	if len(pins) == 0 {
		return defaultPins(sliders), nil
	}
	if len(pins) != sliders {
		return nil, fmt.Errorf("Choose one pin for each slider")
	}
	seen := map[int]bool{}
	for _, p := range pins {
		if p < 0 || p >= b.AnalogPins {
			return nil, fmt.Errorf("The %s has no pin A%d", b.Name, p)
		}
		if seen[p] {
			return nil, fmt.Errorf("Two sliders use pin A%d. Choose a different pin for each slider", p)
		}
		seen[p] = true
	}
	if sliders == 1 && pins[0] != 0 {
		return nil, fmt.Errorf("The firmware for 1 slider reads only pin A0")
	}
	return pins, nil
}

// pinTable is the pin table of the deej firmware with the default pins
func pinTable(b flashBoard) []byte {
	out := make([]byte, 0, firmwarePinSlots*2+2)
	for i := 0; i < firmwarePinSlots; i++ {
		out = append(out, b.AnalogBase+byte(i), 0)
	}
	return append(out, '|', 0)
}

// patchFirmwarePins writes pins into the pin table of a deej firmware image. it returns a copy.
// the default pins need no table (the 1 slider firmware has none)
func patchFirmwarePins(image []byte, b flashBoard, pins []int) ([]byte, error) {
	same := true
	for i, p := range pins {
		if p != i {
			same = false
		}
	}
	if same {
		return image, nil
	}
	table := pinTable(b)
	at := bytes.Index(image, table)
	if at < 0 || bytes.Count(image, table) != 1 {
		return nil, fmt.Errorf("deej cannot set the pins in this firmware")
	}
	// the firmware reads only the first len(pins) slots. the other slots get pins that are not
	// chosen, so all pins in the table differ (findFirmwarePins needs that)
	full := append([]int(nil), pins...)
	used := map[int]bool{}
	for _, p := range pins {
		used[p] = true
	}
	for p := 0; len(full) < firmwarePinSlots; p++ {
		if !used[p] {
			full = append(full, p)
		}
	}
	out := append([]byte(nil), image...)
	for i, p := range full {
		out[at+2*i] = b.AnalogBase + byte(p)
	}
	return out, nil
}

// findFirmwarePins finds the slider pins in a program read from a board: a run of ints that are
// analog pins of the board, all different, followed by the string "|". nil when there is no
// such run, or more than one (then deej does not know)
func findFirmwarePins(data []byte, b flashBoard) []int {
	var found []int
	count := 0
	for i := 0; i+1 < len(data); i++ {
		if data[i] != '|' || data[i+1] != 0 {
			continue
		}
		var pins []int
		seen := map[int]bool{}
		for j := i - 2; j >= 0 && len(pins) < b.AnalogPins; j -= 2 {
			v, hi := int(data[j])-int(b.AnalogBase), data[j+1]
			if hi != 0 || v < 0 || v >= b.AnalogPins || seen[v] {
				break
			}
			seen[v] = true
			pins = append([]int{v}, pins...)
		}
		if len(pins) >= 2 {
			found = pins
			count++
		}
	}
	if count != 1 {
		return nil
	}
	return found
}

// pinsCheck compares the pins of the program on the board with the chosen pins. only the
// sliders that both have are compared (the stock table has 6 pins, a 5 slider board uses 5)
func pinsCheck(boardPins, chosen []int) error {
	if boardPins == nil {
		return nil
	}
	n := len(chosen)
	if len(boardPins) < n {
		n = len(boardPins)
	}
	for i := 0; i < n; i++ {
		if boardPins[i] != chosen[i] {
			return &pinsDifferError{board: boardPins[:n], chosen: chosen}
		}
	}
	return nil
}

// pinsChecker finds the pins of the program read from the board, shows them in the status and
// stops the job when they differ from the chosen pins (unless allow)
func pinsChecker(b flashBoard, chosen []int, allow bool, prog *flashProgress) func([]byte) error {
	return func(data []byte) error {
		found := findFirmwarePins(data, b)
		prog.setBoardPins(found)
		if allow {
			return nil
		}
		return pinsCheck(found, chosen)
	}
}
