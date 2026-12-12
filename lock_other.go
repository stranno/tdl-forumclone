//go:build !windows && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package main

import (
	"fmt"
	"os"
	"runtime"
)

func tryFileLock(f *os.File) error {
	return fmt.Errorf("safe file locking is not implemented for %s", runtime.GOOS)
}
