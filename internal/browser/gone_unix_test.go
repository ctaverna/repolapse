//go:build unix

package browser

import (
	"errors"
	"syscall"
	"testing"
)

// checkGone fails when the process is still there.
func checkGone(t *testing.T, pid int) {
	t.Helper()
	if pid == 0 {
		t.Fatal("the stand-in did not say its process number")
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("process %d is still there: %v", pid, err)
	}
}
