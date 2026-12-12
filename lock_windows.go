package main

import (
	"os"
	"syscall"
	"unsafe"
)

var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

// Lock byte 0 (even beyond EOF). Nonblocking, exclusive, released when the
// handle is closed, including forced process termination by Windows.
func tryFileLock(f *os.File) error {
	var ov syscall.Overlapped
	const failImmediately = 1
	const exclusiveLock = 2
	r, _, err := lockFileEx.Call(f.Fd(), failImmediately|exclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
	if r == 0 {
		return err
	}
	return nil
}
