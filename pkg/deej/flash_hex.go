package deej

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
)

// the biggest flash image we accept (the biggest chip we flash has 32 KB)
const maxHexImage = 256 * 1024

// parseIntelHex turns an Intel HEX file into a flat image that starts at address 0.
// gaps are filled with 0xFF (the value of erased flash)
func parseIntelHex(data []byte) ([]byte, error) {
	var image []byte
	base := 0
	sawEOF := false

	for n, raw := range strings.Split(string(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if sawEOF {
			return nil, fmt.Errorf("hex line %d: data after the end record", n+1)
		}
		if line[0] != ':' {
			return nil, fmt.Errorf("hex line %d: no start code", n+1)
		}
		rec, err := hex.DecodeString(line[1:])
		if err != nil {
			return nil, fmt.Errorf("hex line %d: bad characters", n+1)
		}
		if len(rec) < 5 || len(rec) != int(rec[0])+5 {
			return nil, fmt.Errorf("hex line %d: bad length", n+1)
		}

		var sum byte
		for _, b := range rec {
			sum += b
		}
		if sum != 0 {
			return nil, fmt.Errorf("hex line %d: checksum error", n+1)
		}

		length := int(rec[0])
		addr := int(rec[1])<<8 | int(rec[2])
		payload := rec[4 : 4+length]

		switch rec[3] {
		case 0x00:
			start := base + addr
			end := start + length
			if end > maxHexImage {
				return nil, fmt.Errorf("hex line %d: address is too high", n+1)
			}
			for len(image) < end {
				image = append(image, 0xFF)
			}
			copy(image[start:end], payload)
		case 0x01:
			sawEOF = true
		case 0x02:
			if length != 2 {
				return nil, fmt.Errorf("hex line %d: bad address record", n+1)
			}
			base = (int(payload[0])<<8 | int(payload[1])) << 4
		case 0x04:
			if length != 2 {
				return nil, fmt.Errorf("hex line %d: bad address record", n+1)
			}
			base = (int(payload[0])<<8 | int(payload[1])) << 16
		case 0x03, 0x05:
			// start address records do not matter for AVR
		default:
			return nil, fmt.Errorf("hex line %d: unknown record type", n+1)
		}
	}

	if !sawEOF {
		return nil, fmt.Errorf("hex file has no end record")
	}
	if len(image) == 0 {
		return nil, fmt.Errorf("hex file has no data")
	}
	return image, nil
}

// padImage returns the image padded with 0xFF to a multiple of size
func padImage(image []byte, size int) []byte {
	out := append([]byte(nil), image...)
	for len(out)%size != 0 {
		out = append(out, 0xFF)
	}
	return out
}
