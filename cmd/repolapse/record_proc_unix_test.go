//go:build unix

package main

import (
	"errors"
	"syscall"
	"testing"
)

// checkProcessGone fails when the process is still there.
func checkProcessGone(t *testing.T, pid int) {
	t.Helper()
	if pid == 0 {
		t.Fatal("the stand-in did not say its process number")
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("process %d is still there: %v", pid, err)
	}
}
