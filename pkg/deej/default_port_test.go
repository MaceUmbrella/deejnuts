package deej

import (
	"regexp"
	"testing"
)

// new installs must find the board on any port: the template that a first start writes uses
// com_port: auto (the code default in NewConfig is autoCOMPort too)
func TestNewInstallComPortIsAuto(t *testing.T) {
	if autoCOMPort != "auto" {
		t.Fatalf("autoCOMPort = %q", autoCOMPort)
	}
	if !regexp.MustCompile(`(?m)^com_port: auto\r?$`).Match(defaultConfigTemplate) {
		t.Error("default_config.yaml does not set com_port: auto")
	}
}
