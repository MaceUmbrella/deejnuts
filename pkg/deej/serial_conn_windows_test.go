package deej

import (
	"io"
	"testing"
)

type fakeGoSerialPort struct {
	f  io.Closer
	fd uintptr
}

func (*fakeGoSerialPort) Read([]byte) (int, error)  { return 0, nil }
func (*fakeGoSerialPort) Write([]byte) (int, error) { return 0, nil }
func (*fakeGoSerialPort) Close() error              { return nil }

type otherConn struct{ io.ReadWriteCloser }

func TestSerialHandle(t *testing.T) {
	if h, ok := serialHandle(&fakeGoSerialPort{fd: 1234}); !ok || h != 1234 {
		t.Fatalf("got %v %v", h, ok)
	}
	if _, ok := serialHandle(otherConn{}); ok {
		t.Fatal("found a handle in a value without fd")
	}
	if _, ok := serialHandle(nil); ok {
		t.Fatal("found a handle in nil")
	}
	var nilPort *fakeGoSerialPort
	if _, ok := serialHandle(nilPort); ok {
		t.Fatal("found a handle in a nil pointer")
	}
	// a handle that is not a port: no panic, just false
	if setSerialWriteTimeout(&fakeGoSerialPort{fd: 0}) {
		t.Fatal("set a timeout on handle 0")
	}
	cancelSerialIO(&fakeGoSerialPort{fd: 0})
}
