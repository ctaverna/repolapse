package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A filtered export replays like the repository with the same filter.
func TestFilteredExportRoundTrip(t *testing.T) {
	r := exportRepo(t)
	filter := []string{"--only", "src", "--exclude", "m1", "--exclude", "f0.*"}
	with := func(args ...string) []string { return append(args, filter...) }

	want, _, code := runCLI(t, with("--plain", "--duration", "5", r.Dir)...)
	if code != 0 {
		t.Fatalf("plain exit %d", code)
	}
	if !strings.HasSuffix(want, "TOTAL files=6 commits=2\n") {
		t.Errorf("the replay ends with %q", want[max(0, len(want)-60):])
	}
	file := filepath.Join(t.TempDir(), "h.json.gz")
	_, errOut, code := runCLI(t, with("export", "-o", file, r.Dir)...)
	if code != 0 {
		t.Fatalf("export exit %d: %s", code, errOut)
	}
	for _, line := range []string{"filter: 2 of 4 commits, 6 of 13 files\n", "exported 2 commits, 1 authors, 6 files"} {
		if !strings.Contains(errOut, line) {
			t.Errorf("no %q in %q", line, errOut)
		}
	}
	if got, _, _ := runCLI(t, "--plain", "--duration", "5", file); got != want {
		t.Errorf("the replay of the filtered file differs from the filtered replay")
	}
	whole := filepath.Join(t.TempDir(), "whole.json")
	if _, _, code := runCLI(t, "export", "-o", whole, r.Dir); code != 0 {
		t.Fatal("export failed")
	}
	if got, _, _ := runCLI(t, with("--plain", "--duration", "5", whole)...); got != want {
		t.Errorf("the filtered replay of the file differs from the filtered replay of the repository")
	}
}

func TestExportFiltersFirst(t *testing.T) {
	r := exportRepo(t)
	out, _, code := runCLI(t, "export", "--only", "src", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, word := range []string{"Grace", "readme", "docs", "only"} {
		if strings.Contains(out, word) {
			t.Errorf("the file holds %q", word)
		}
	}
	// The limit is on the commits that are left.
	if _, errOut, code := runCLI(t, "export", "--only", "doc", "--max-commits", "1", r.Dir); code != 0 {
		t.Errorf("--max-commits: exit %d: %s", code, errOut)
	}
	// Patterns are matched against the names, not against the labels.
	out, errOut, code := runCLI(t, "export", "--anonymize", "--only", "src/m0", r.Dir)
	if code != 0 || !strings.Contains(errOut, "exported 1 commits, 1 authors, 4 files") || strings.Contains(out, "src") {
		t.Errorf("--anonymize: exit %d: %s", code, errOut)
	}
}

// pngPath is a name for a picture, in a folder of its own.
func pngPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "x.png")
}

func TestFilterReport(t *testing.T) {
	r := exportRepo(t)
	const line = "filter: 1 of 4 commits, 1 of 13 files\n"
	out, errOut, code := runCLI(t, "stats", "--only", "doc", r.Dir)
	if code != 0 || errOut != line || !strings.Contains(out, "commits:    1\n") {
		t.Errorf("stats: exit %d, %q, %q", code, errOut, out)
	}
	if _, errOut, _ := runCLI(t, "stats", r.Dir); errOut != "" {
		t.Errorf("stats without a filter says %q", errOut)
	}
	// The text says it on a terminal only; a file always does.
	if _, errOut, code := runCLI(t, "--plain", "--only", "doc", r.Dir); code != 0 || errOut != "" {
		t.Errorf("plain: exit %d, %q", code, errOut)
	}
	_, errOut, code = runCLI(t, "-o", pngPath(t), "--size", "640x384", "--duration", "1", "--fps", "2", "--only", "doc", r.Dir)
	if code != 0 || !strings.HasPrefix(errOut, line) {
		t.Errorf("png: exit %d, %q", code, errOut)
	}
}

func TestPictureDateOnFilteredCommits(t *testing.T) {
	r := exportRepo(t)
	// The docs are the last commit, on 2 January; without them it ends the day before.
	args := []string{"-o", pngPath(t), "--size", "640x384", "--at", "2001-01-02", r.Dir}
	if _, errOut, code := runCLI(t, args...); code != 0 {
		t.Errorf("whole history: exit %d: %s", code, errOut)
	}
	_, errOut, code := runCLI(t, append(args, "--only", "src/m0")...)
	if code != 1 || !strings.Contains(errOut, "the replay ends on 2001-01-01") {
		t.Errorf("filtered: exit %d: %s", code, errOut)
	}
}

func TestFilterErrors(t *testing.T) {
	r := exportRepo(t)
	for _, cmd := range [][]string{{"--plain"}, {"-o", pngPath(t), "--size", "640x384"}, {"stats"}, {"export"}} {
		for _, tc := range []struct {
			args []string
			code int
			want string
		}{
			{[]string{"--exclude", "["}, 2, "repolapse: --exclude \"[\": unclosed [\n"},
			{[]string{"--only", "src", "--only", ""}, 2, "repolapse: --only \"\": empty pattern\n"},
			{[]string{"--only", "nowhere"}, 1, "repolapse: no file matches the filters\n"},
			{[]string{"--exclude", "*"}, 1, "repolapse: no file matches the filters\n"},
			{[]string{"--since", "2001-01-01T17:00:00Z", "--only", "src/m0"}, 1, "repolapse: no commit changes the files the filters keep\n"},
		} {
			args := append(append(append([]string{}, cmd...), tc.args...), r.Dir)
			out, errOut, code := runCLI(t, args...)
			if code != tc.code || errOut != tc.want || out != "" {
				t.Errorf("%q: exit %d, %q; want %d, %q", args[:len(args)-1], code, errOut, tc.code, tc.want)
			}
		}
	}
}
