package deej

import (
	"io"
	"reflect"
	"syscall"
	"unsafe"
)

// a board program that never reads (the upstream deej sketch, the owner's own program) lets its
// USB buffer fill up. go-serial sets no write timeout, so a write to such a board never ends, and
// an unfinished write keeps the port open after Close: deej (and the flasher) then get "Access is
// denied" until deej exits. so: every write gets a timeout, and Close cancels what is still running

var (
	kernel32SerialDLL   = syscall.NewLazyDLL("kernel32.dll")
	procGetCommTimeouts = kernel32SerialDLL.NewProc("GetCommTimeouts")
	procSetCommTimeouts = kernel32SerialDLL.NewProc("SetCommTimeouts")
	procCancelIoEx      = kernel32SerialDLL.NewProc("CancelIoEx")
)

// serialWriteTimeoutMs is the longest one write to the board can take
const serialWriteTimeoutMs = 500

type commTimeouts struct {
	ReadIntervalTimeout         uint32
	ReadTotalTimeoutMultiplier  uint32
	ReadTotalTimeoutConstant    uint32
	WriteTotalTimeoutMultiplier uint32
	WriteTotalTimeoutConstant   uint32
}

// serialHandle finds the Windows handle in a go-serial port (its unexported field "fd")
func serialHandle(conn io.ReadWriteCloser) (syscall.Handle, bool) {
	v := reflect.ValueOf(conn)
	if !v.IsValid() || v.Kind() != reflect.Ptr || v.IsNil() {
		return 0, false
	}
	v = v.Elem()
	if v.Kind() != reflect.Struct {
		return 0, false
	}
	f := v.FieldByName("fd")
	if !f.IsValid() || f.Kind() != reflect.Uintptr {
		return 0, false
	}
	return syscall.Handle(f.Uint()), true
}

// setSerialWriteTimeout gives every write on conn a time limit. the read timeouts stay as they are
func setSerialWriteTimeout(conn io.ReadWriteCloser) bool {
	h, ok := serialHandle(conn)
	if !ok {
		return false
	}
	var t commTimeouts
	if r, _, _ := procGetCommTimeouts.Call(uintptr(h), uintptr(unsafe.Pointer(&t))); r == 0 {
		return false
	}
	t.WriteTotalTimeoutMultiplier = 0
	t.WriteTotalTimeoutConstant = serialWriteTimeoutMs
	r, _, _ := procSetCommTimeouts.Call(uintptr(h), uintptr(unsafe.Pointer(&t)))
	return r != 0
}

// cancelSerialIO cancels the reads and writes that still run on conn, so Close frees the port
func cancelSerialIO(conn io.ReadWriteCloser) {
	if h, ok := serialHandle(conn); ok {
		procCancelIoEx.Call(uintptr(h), 0)
	}
}
