package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/testrepo"
)

func TestRunVersion(t *testing.T) {
	if got := run([]string{"--version"}); got != 0 {
		t.Fatalf("run(--version) = %d, want 0", got)
	}
}

func TestStats(t *testing.T) {
	r := testrepo.New(t)
	r.Write("a.txt", "a")
	r.Write("dir/b.txt", "b")
	r.Commit("first")
	r.Author("Grace Hopper")
	r.Remove("a.txt")
	r.Commit("second")

	var out, errOut bytes.Buffer
	if code := runStats([]string{r.Dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{"commits:    2", "authors:    2", "files:      1 at the last commit"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestStatsErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runStats(nil, &out, &errOut); code != 2 {
		t.Errorf("no repository: exit %d, want 2", code)
	}
	errOut.Reset()
	if code := runStats([]string{filepath.Join(t.TempDir(), "missing")}, &out, &errOut); code != 1 {
		t.Errorf("missing directory: exit %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "repolapse:") {
		t.Errorf("error message = %q", errOut.String())
	}
}

func TestRunBadFlag(t *testing.T) {
	if got := run([]string{"--no-such-flag"}); got != 2 {
		t.Fatalf("run(--no-such-flag) = %d, want 2", got)
	}
}
