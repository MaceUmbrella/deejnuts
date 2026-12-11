package deej

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// backups of the program on a board: <config dir>/firmware-backups/<board>-<date>_<time>.hex
// with a .json file of the same name that holds the details

const (
	backupFolderName = "firmware-backups"
	maxFwBackups     = 20
	backupTimeFormat = "2006-01-02_15-04-05"
)

var backupNameRe = regexp.MustCompile(`^([a-z0-9]+)-(\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}(?:-\d+)?)\.hex$`)

type fwBackupMeta struct {
	Board     string `json:"board"`
	Port      string `json:"port"`
	Bytes     int    `json:"bytes"`
	Created   string `json:"created"` // RFC 3339
	Signature string `json:"signature"`
}

// fwBackupInfo is one line of the list in the settings window
type fwBackupInfo struct {
	File    string `json:"file"`
	Board   string `json:"board"`
	Family  string `json:"family"` // chip signature, as hex text
	Created string `json:"created"`
	Bytes   int    `json:"bytes"`
}

func signatureText(sig [3]byte) string { return fmt.Sprintf("%02X%02X%02X", sig[0], sig[1], sig[2]) }

// trimImage removes the 0xFF bytes (erased flash) at the end, rounded up to 16 bytes.
// an empty board gives 16 bytes
func trimImage(image []byte) []byte {
	n := len(image)
	for n > 0 && image[n-1] == 0xFF {
		n--
	}
	if n == 0 {
		n = 1
	}
	n = (n + 15) / 16 * 16
	if n > len(image) {
		out := append([]byte(nil), image...)
		for len(out) < n {
			out = append(out, 0xFF)
		}
		return out
	}
	return append([]byte(nil), image[:n]...)
}

func hexRecord(typ byte, addr int, data []byte) string {
	b := append([]byte{byte(len(data)), byte(addr >> 8), byte(addr), typ}, data...)
	var sum byte
	for _, x := range b {
		sum += x
	}
	b = append(b, -sum)
	return ":" + strings.ToUpper(hex.EncodeToString(b)) + "\r\n"
}

// writeIntelHex writes an image that starts at address 0 as an Intel HEX file: 16 data bytes per
// record, an extended address record for each 64 KB, and the end record
func writeIntelHex(image []byte) []byte {
	var sb strings.Builder
	for i := 0; i < len(image); i += 16 {
		if i%0x10000 == 0 && i > 0 {
			sb.WriteString(hexRecord(0x04, 0, []byte{byte(i >> 24), byte(i >> 16)}))
		}
		end := i + 16
		if end > len(image) {
			end = len(image)
		}
		sb.WriteString(hexRecord(0x00, i&0xFFFF, image[i:end]))
	}
	sb.WriteString(":00000001FF\r\n")
	return []byte(sb.String())
}

// saveFwBackup writes a trimmed copy of the program to dir and removes old copies.
// it returns the name of the .hex file
func saveFwBackup(dir string, board flashBoard, port string, data []byte, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	trimmed := trimImage(data)
	stamp := now.Format(backupTimeFormat)
	name := fmt.Sprintf("%s-%s.hex", board.ID, stamp)
	for n := 2; ; n++ {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("%s-%s-%d.hex", board.ID, stamp, n)
	}
	meta := fwBackupMeta{Board: board.ID, Port: port, Bytes: len(trimmed), Created: now.Format(time.RFC3339), Signature: signatureText(board.Signature)}
	js, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return "", err
	}
	hexPath := filepath.Join(dir, name)
	if err := os.WriteFile(hexPath, writeIntelHex(trimmed), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(sidecarPath(hexPath), js, 0o644); err != nil {
		os.Remove(hexPath)
		return "", err
	}
	pruneFwBackups(dir, maxFwBackups, name)
	return name, nil
}

func sidecarPath(hexPath string) string { return strings.TrimSuffix(hexPath, ".hex") + ".json" }

// fwBackupFiles lists the backup names in dir, newest first. the name sorts by date and time
func fwBackupFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type item struct {
		name, stamp string
		n           int // the "-N" suffix of a same-second copy, 0 = none
	}
	var items []item
	for _, e := range entries {
		if m := backupNameRe.FindStringSubmatch(e.Name()); m != nil && !e.IsDir() {
			it := item{name: e.Name(), stamp: m[2]}
			if len(m[2]) > len(backupTimeFormat) {
				it.stamp = m[2][:len(backupTimeFormat)]
				it.n, _ = strconv.Atoi(m[2][len(backupTimeFormat)+1:])
			}
			items = append(items, it)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].stamp != items[j].stamp {
			return items[i].stamp > items[j].stamp
		}
		if items[i].n != items[j].n {
			return items[i].n > items[j].n
		}
		return items[i].name > items[j].name
	})
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.name
	}
	return names
}

// pruneFwBackups keeps the newest keep backups. it never removes the file named protect
// (the backup that was just written)
func pruneFwBackups(dir string, keep int, protect string) {
	names := fwBackupFiles(dir)
	for i := keep; i < len(names); i++ {
		if names[i] == protect {
			continue
		}
		p := filepath.Join(dir, names[i])
		os.Remove(p)
		os.Remove(sidecarPath(p))
	}
}

// readFwBackupMeta reads the details of a backup. without a .json file it uses the file name
func readFwBackupMeta(dir, name string) fwBackupMeta {
	var meta fwBackupMeta
	if raw, err := os.ReadFile(sidecarPath(filepath.Join(dir, name))); err == nil {
		_ = json.Unmarshal(raw, &meta)
	}
	if m := backupNameRe.FindStringSubmatch(name); m != nil && meta.Board == "" {
		meta.Board = m[1]
	}
	if meta.Created == "" {
		if t, err := time.ParseInLocation(backupTimeFormat, backupNameRe.FindStringSubmatch(name)[2][:19], time.Local); err == nil {
			meta.Created = t.Format(time.RFC3339)
		}
	}
	if meta.Bytes == 0 {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
			meta.Bytes = int(st.Size()) // not exact: only used when the .json file is missing
		}
	}
	if meta.Signature == "" {
		if b, ok := findFlashBoard(meta.Board); ok {
			meta.Signature = signatureText(b.Signature)
		}
	}
	return meta
}

// listFwBackups gives the backups in dir, newest first
func listFwBackups(dir string) []fwBackupInfo {
	out := []fwBackupInfo{}
	for _, name := range fwBackupFiles(dir) {
		m := readFwBackupMeta(dir, name)
		out = append(out, fwBackupInfo{File: name, Board: m.Board, Family: m.Signature, Created: m.Created, Bytes: m.Bytes})
	}
	return out
}

// safeFwBackupName checks that name is a plain backup file name: no folder, no "..", no other file
func safeFwBackupName(name string) error {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) || !backupNameRe.MatchString(name) {
		return fmt.Errorf("That is not a backup file name")
	}
	return nil
}

// loadFwBackup reads and checks a backup for a board. a backup of another chip needs force
func loadFwBackup(dir, name string, board flashBoard, force bool) ([]byte, error) {
	if err := safeFwBackupName(name); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("The backup file does not exist")
		}
		return nil, err
	}
	meta := readFwBackupMeta(dir, name)
	if !force && meta.Signature != "" && meta.Signature != signatureText(board.Signature) {
		return nil, fmt.Errorf("This backup is from another type of board (%s). Select that board, or confirm to use it anyway.", meta.Board)
	}
	return checkImage(raw, board)
}

// checkImage parses a hex file and checks that it fits in the program space of the board
func checkImage(raw []byte, board flashBoard) ([]byte, error) {
	image, err := parseIntelHex(raw)
	if err != nil {
		return nil, fmt.Errorf("The .hex file is not valid: %w", err)
	}
	if len(image) > board.FlashBytes {
		return nil, fmt.Errorf("The program is too big for this board")
	}
	return image, nil
}

// backupSaver returns the function that saves the program that was read from the board
func (e *flashEnv) backupSaver(board flashBoard, port string, prog *flashProgress) func([]byte) error {
	return func(data []byte) error {
		name, err := saveFwBackup(e.backupDir(), board, port, data, e.now())
		if err != nil {
			return err
		}
		prog.setBackup(name)
		return nil
	}
}
