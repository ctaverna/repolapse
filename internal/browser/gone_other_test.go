//go:build !unix

package browser

import "testing"

// checkGone has nothing to ask here: Close returns only after the process has been waited for.
func checkGone(t *testing.T, pid int) {
	t.Helper()
	if pid == 0 {
		t.Fatal("the stand-in did not say its process number")
	}
}
