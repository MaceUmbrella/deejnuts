package deej

import (
	"reflect"
	"testing"
)

func TestNewBoardPorts(t *testing.T) {
	seen := map[string]bool{}
	ports := []PortInfo{{Name: "COM3", Likely: true}, {Name: "COM1"}}
	if got := newBoardPorts(seen, ports); !reflect.DeepEqual(got, []string{"COM3"}) {
		t.Fatalf("first = %v", got)
	}
	if got := newBoardPorts(seen, ports); len(got) != 0 {
		t.Fatalf("same again = %v", got)
	}
	ports = append(ports, PortInfo{Name: "COM5", Likely: true})
	if got := newBoardPorts(seen, ports); !reflect.DeepEqual(got, []string{"COM5"}) {
		t.Fatalf("new port = %v", got)
	}
}

func TestSubscribeDeviceChangeGetsSignal(t *testing.T) {
	ch := subscribeDeviceChange()
	notifyDeviceChange()
	<-ch
	<-deviceChangeSignal // keep the shared signal empty for other tests
}
