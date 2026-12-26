//go:build !unix

package main

import "testing"

// checkProcessGone has nothing to ask here: the command returns only after
// ffmpeg has been waited for, and the temporary file could not be removed
// before that.
func checkProcessGone(t *testing.T, pid int) {
	t.Helper()
	if pid == 0 {
		t.Fatal("the stand-in did not say its process number")
	}
}
