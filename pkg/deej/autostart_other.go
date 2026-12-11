//go:build !windows

package deej

// repairAutostart only fixes the Windows Run key. elsewhere there is nothing to repair
func repairAutostart() (string, error) {
	return "", nil
}
