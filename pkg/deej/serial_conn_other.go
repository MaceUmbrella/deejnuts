//go:build !windows

package deej

import "io"

// on Linux and macOS a write that hangs does not keep the port open after Close

func setSerialWriteTimeout(conn io.ReadWriteCloser) bool { return true }

func cancelSerialIO(conn io.ReadWriteCloser) {}
