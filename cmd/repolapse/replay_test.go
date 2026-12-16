package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

func replayRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	for i := 0; i < 5; i++ {
		r.Write("src/f"+string(rune('a'+i))+".go", "x")
		r.Commit("commit")
	}
	return r
}

func runCmd(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runWith(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestPlainIsTheDefaultWhenOutputIsNotATerminal(t *testing.T) {
	r := replayRepo(t)
	code, out, errOut := runCmd(r.Dir, "--duration", "1", "--fps", "5")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if n := strings.Count(out, "FRAME "); n != 5 {
		t.Errorf("%d frames, want 5 (1 second at 5 fps)", n)
	}
	if !strings.Contains(out, "TOTAL files=5 commits=5") {
		t.Errorf("no total in the output:\n%s", out)
	}
}

func TestPlainFlagAndInterspersedFlags(t *testing.T) {
	r := replayRepo(t)
	// Flags before, between and after the repository.
	for _, args := range [][]string{
		{"--plain", "--duration", "2", r.Dir, "--fps", "2"},
		{"--duration", "2", "--fps", "2", "--plain", r.Dir},
		{r.Dir, "--plain", "--duration", "2", "--fps", "2"},
	} {
		code, out, errOut := runCmd(args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errOut)
		}
		if !strings.HasPrefix(out, "FRAME 1 COMMIT ") || strings.Count(out, "\nFRAME ") != 3 {
			t.Errorf("%v: unexpected output:\n%s", args, out)
		}
	}
}

func TestWindowFlags(t *testing.T) {
	r := replayRepo(t)
	// Commits are six hours apart from 2001-01-01 16:00.
	code, out, errOut := runCmd(r.Dir, "--plain", "--until", "2001-01-01T23:00:00", "--duration", "1", "--fps", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "TOTAL files=2 commits=2") {
		t.Errorf("--until did not cut the history:\n%s", out)
	}
	code, out, errOut = runCmd(r.Dir, "--plain", "--since", "2001-01-02T00:00:00", "--duration", "1", "--fps", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.Contains(out, "commits=5") {
		t.Errorf("--since did not cut the history:\n%s", out)
	}
}

func TestReplayErrors(t *testing.T) {
	r := replayRepo(t)
	cases := []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"no repository", nil, 2, "usage"},
		{"two repositories", []string{r.Dir, r.Dir}, 2, "usage"},
		{"unknown flag", []string{"--no-such-flag", r.Dir}, 2, "flag provided but not defined"},
		{"zero fps", []string{"--fps", "0", r.Dir}, 2, "--fps"},
		{"negative duration", []string{"--duration", "-3", r.Dir}, 2, "--duration"},
		{"zero duration", []string{"--duration", "0", r.Dir}, 2, "--duration"},
		{"not a number", []string{"--duration", "abc", r.Dir}, 2, "invalid value"},
		{"missing directory", []string{"--plain", filepath.Join(t.TempDir(), "missing")}, 1, "repolapse:"},
		{"empty window", []string{"--plain", "--until", "1990-01-01T00:00:00", r.Dir}, 1, "no commits"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runCmd(c.args...)
			if code != c.code {
				t.Errorf("exit %d, want %d (stderr: %s)", code, c.code, errOut)
			}
			if !strings.Contains(errOut, c.msg) {
				t.Errorf("stderr %q lacks %q", errOut, c.msg)
			}
			if out != "" {
				t.Errorf("stdout should be empty on an error, got %q", out)
			}
		})
	}
}

func TestVersionString(t *testing.T) {
	saved := version
	defer func() { version = saved }()

	version = "1.2.3"
	if got := versionString(); got != "1.2.3" {
		t.Errorf("a version set at build time = %q", got)
	}
	// Without one, a test binary has no module version either, so it says dev.
	version = "dev"
	if got := versionString(); got != "dev" && !strings.HasPrefix(got, "0") {
		t.Errorf("without a version = %q", got)
	}
	if strings.HasPrefix(versionString(), "v") {
		t.Errorf("the version has a leading v: %q", versionString())
	}
}

func TestVersionFlag(t *testing.T) {
	code, out, _ := runCmd("--version")
	if code != 0 || !strings.HasPrefix(out, "repolapse ") {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestFrameCount(t *testing.T) {
	cases := []struct {
		duration float64
		fps      int
		want     int
	}{
		{60, 12, 720}, {10, 12, 120}, {0.01, 1, 1}, {2.5, 1, 2}, {3.5, 1, 4}, {1.5, 5, 8},
	}
	for _, c := range cases {
		if got := replay.FrameCount(c.duration, c.fps); got != c.want {
			t.Errorf("FrameCount(%v, %d) = %d, want %d", c.duration, c.fps, got, c.want)
		}
	}
}
