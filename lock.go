package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// The lock is held by an open file handle, not by the existence of the file.
// Never unlink a lock file: on Unix that can create two independently locked
// inodes. The OS releases the lock when the handle closes or the process dies.
func acquireLock(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.IsDir() {
			return nil, fmt.Errorf("legacy lock directory %s: close all older ForumClone processes and remove this directory once, then retry", path)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("lock path %s is not a regular file", path)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("inspect lock %s: %w", path, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", path, err)
	}
	if err = tryFileLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot acquire %s (another process may be active): %w", path, err)
	}
	return f, nil
}
