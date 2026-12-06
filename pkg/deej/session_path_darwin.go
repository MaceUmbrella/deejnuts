package deej

import (
	"fmt"
	"os/exec"
	"strings"
)

func processPathByPID(pid uint32) string {
	out, err := exec.Command("ps", "-o", "comm=", "-p", fmt.Sprint(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
