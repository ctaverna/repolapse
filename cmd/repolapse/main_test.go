package main

import "testing"

func TestRunVersion(t *testing.T) {
	if got := run([]string{"--version"}); got != 0 {
		t.Fatalf("run(--version) = %d, want 0", got)
	}
}

func TestRunBadFlag(t *testing.T) {
	if got := run([]string{"--no-such-flag"}); got != 2 {
		t.Fatalf("run(--no-such-flag) = %d, want 2", got)
	}
}
