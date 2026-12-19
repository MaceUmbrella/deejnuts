package deej

import (
	"bytes"
	"fmt"
)

// lightsMarker is the start of the string lightBoot in the deej firmware ("DEEJLIGHTS=<0-3>").
// the digit after it is the light mode at power-up. deej finds the marker in the image and writes
// the digit the user chose
const lightsMarker = "DEEJLIGHTS="

// lightModeDigit gives the firmware digit of a lights setting: normal 0, off 1, modes 2, activity 3
func lightModeDigit(lights string) int {
	switch normalizeBoardLights(lights) {
	case boardLightsOff:
		return 1
	case boardLightsModes:
		return 2
	case boardLightsActivity:
		return 3
	}
	return 0
}

// patchFirmwareLights writes the start light mode (0-3) into a deej firmware image. it returns a copy
func patchFirmwareLights(image []byte, mode int) ([]byte, error) {
	if mode < 0 || mode > 3 {
		return nil, fmt.Errorf("The lights mode is not valid")
	}
	marker := []byte(lightsMarker)
	at := bytes.Index(image, marker)
	if at < 0 || bytes.Count(image, marker) != 1 {
		return nil, fmt.Errorf("deej cannot set the lights in this firmware")
	}
	out := append([]byte(nil), image...)
	out[at+len(marker)] = byte('0' + mode)
	return out, nil
}
