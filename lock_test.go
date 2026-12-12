package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLockReacquire(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json.lock")
	a, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := acquireLock(path); err == nil {
		b.Close()
		a.Close()
		t.Fatal("second lock succeeded")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	b.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("guard file must remain", err)
	}
}

func TestLockLegacyDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.lock")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if f, err := acquireLock(path); err == nil {
		f.Close()
		t.Fatal("legacy lock acquired")
	} else if !strings.Contains(err.Error(), "legacy lock directory") {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Fatal("legacy lock was modified", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestLockCrashRecovery(t *testing.T) {
	if path := os.Getenv("FORUMCLONE_TEST_LOCK_CHILD"); path != "" {
		f, err := acquireLock(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := os.WriteFile(path+".ready", []byte("ready"), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(60 * time.Second)
		return
	}
	path := filepath.Join(t.TempDir(), "transfer.lock")
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockCrashRecovery$")
	cmd.Env = append(os.Environ(), "FORUMCLONE_TEST_LOCK_CHILD="+path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(path + ".ready"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not acquire lock")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if f, err := acquireLock(path); err == nil {
		f.Close()
		t.Fatal("active child lock acquired")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	waited = true
	// Windows can release handles asynchronously after process exit.
	deadline = time.Now().Add(5 * time.Second)
	for {
		f, err := acquireLock(path)
		if err == nil {
			f.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lock not released after crash", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
