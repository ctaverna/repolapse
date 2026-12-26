package main

import (
	"strings"
	"testing"
)

func TestSnapshotFrame(t *testing.T) {
	r := replayRepo(t)
	code, out, errOut := runCmd("snapshot", "--frame", "3", "--duration", "1", "--fps", "5", "--size", "40x14", "--color", "none", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.Contains(out, "\x1b") {
		t.Errorf("colour none still has escape sequences")
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\r\n")
	if len(lines) != 14 {
		t.Fatalf("%d rows, want 14", len(lines))
	}
	for i, l := range lines {
		if n := len([]rune(l)); n != 40 {
			t.Fatalf("row %d is %d columns, want 40: %q", i, n, l)
		}
	}
}

func TestSnapshotColour(t *testing.T) {
	r := replayRepo(t)
	code, out, errOut := runCmd("snapshot", "--frame", "1", "--duration", "1", "--fps", "5", "--size", "20x8", "--color", "truecolor", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "\x1b[0;38;2;") || !strings.HasSuffix(out, "\x1b[0m\n") {
		t.Errorf("not a true-colour picture: %q", out[:min(len(out), 60)])
	}
	// A buffer is not a terminal: auto gives no colour.
	code, out, _ = runCmd("snapshot", "--frame", "1", "--duration", "1", "--fps", "5", "--size", "20x8", r.Dir)
	if code != 0 || strings.Contains(out, "\x1b") {
		t.Errorf("auto on a pipe should have no colour (exit %d)", code)
	}
}

func TestSnapshotAt(t *testing.T) {
	r := replayRepo(t)
	// Commits are six hours apart from 2001-01-01 16:00: the third is the
	// first on 2001-01-02. With five frames for five commits, each frame is
	// one commit ahead (see Schedule), so frame 2 has applied three. That is
	// the schedule of --pace commits, so the test names it.
	args := []string{"snapshot", "--at", "2001-01-02", "--pace", "commits", "--duration", "1", "--fps", "5", "--size", "80x24", "--color", "none", r.Dir}
	code, out, errOut := runCmd(args...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if want := mustSnapshot(t, r.Dir, "2"); out != want {
		t.Errorf("--at 2001-01-02 is not frame 2")
	}
	if out == mustSnapshot(t, r.Dir, "1") {
		t.Errorf("frames 1 and 2 should differ")
	}
	if code, _, errOut := runCmd("snapshot", "--at", "2030-01-01", "--duration", "1", "--fps", "5", r.Dir); code != 1 || !strings.Contains(errOut, "no frame at or after") {
		t.Errorf("a date after the end: exit %d, %q", code, errOut)
	}
}

func mustSnapshot(t *testing.T, dir, frame string) string {
	t.Helper()
	code, out, errOut := runCmd("snapshot", "--frame", frame, "--pace", "commits", "--duration", "1", "--fps", "5", "--size", "80x24", "--color", "none", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	return out
}

func TestSnapshotErrors(t *testing.T) {
	r := replayRepo(t)
	cases := []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"neither frame nor date", []string{r.Dir}, 2, "usage"},
		{"both", []string{"--frame", "1", "--at", "2001-01-01", r.Dir}, 2, "usage"},
		{"no repository", []string{"--frame", "1"}, 2, "usage"},
		{"frame too big", []string{"--frame", "99", "--duration", "1", "--fps", "5", r.Dir}, 2, "between 1 and 5"},
		{"negative frame", []string{"--frame", "-2", "--duration", "1", "--fps", "5", r.Dir}, 2, "between 1 and 5"},
		{"bad size", []string{"--frame", "1", "--size", "big", r.Dir}, 2, "--size"},
		{"zero size", []string{"--frame", "1", "--size", "0x10", r.Dir}, 2, "--size"},
		{"bad colour", []string{"--frame", "1", "--color", "rainbow", r.Dir}, 2, "rainbow"},
		{"bad fps", []string{"--frame", "1", "--fps", "0", r.Dir}, 2, "--fps"},
		{"missing repository", []string{"--frame", "1", t.TempDir() + "/nope"}, 1, "repolapse:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runCmd(append([]string{"snapshot"}, c.args...)...)
			if code != c.code || !strings.Contains(errOut, c.msg) {
				t.Errorf("exit %d (want %d), stderr %q (want %q)", code, c.code, errOut, c.msg)
			}
			if out != "" {
				t.Errorf("stdout should be empty, got %q", out)
			}
		})
	}
}

func TestParseSize(t *testing.T) {
	for s, want := range map[string][2]int{"120x40": {120, 40}, "80X24": {80, 24}, "1x1": {1, 1}} {
		w, h, err := parseSize(s)
		if err != nil || w != want[0] || h != want[1] {
			t.Errorf("parseSize(%q) = %d, %d, %v", s, w, h, err)
		}
	}
	for _, s := range []string{"", "120", "x", "axb", "0x5", "5x0", "-3x4", "12x"} {
		if _, _, err := parseSize(s); err == nil {
			t.Errorf("parseSize(%q) should fail", s)
		}
	}
}

func TestSnapshotSummary(t *testing.T) {
	r := replayRepo(t)
	code, out, errOut := runCmd("snapshot", "--summary", "--duration", "1", "--fps", "5", "--size", "80x24", "--color", "none", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "5 commits by 1 authors") || !strings.Contains(out, "top builders:") {
		t.Errorf("no summary in the picture:\n%s", out)
	}
	_, last, _ := runCmd("snapshot", "--frame", "5", "--duration", "1", "--fps", "5", "--size", "80x24", "--color", "none", r.Dir)
	if strings.Contains(last, "commits by") {
		t.Errorf("the last frame of the replay already has the summary")
	}
	// The header names the repository by its folder.
	if !strings.Contains(out, "·") {
		t.Errorf("no header in the picture")
	}
}
