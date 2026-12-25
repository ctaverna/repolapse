package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// goUntil is the end of the history of Go that the checks use: just after
// Go 1.0.
const goUntil = "2012-03-29T00:00:00"

func goRepo(t *testing.T) string {
	t.Helper()
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	return repo
}

// TestGoHistoryPlain replays Go from 1972 to Go 1.0: 12,795 commits, 261
// authors, 3,340 files at the end. Set REPOLAPSE_TEST_GO_REPO to a clone of
// golang/go to run it.
func TestGoHistoryPlain(t *testing.T) {
	repo := goRepo(t)
	var out, errOut bytes.Buffer
	start := time.Now()
	// The length, the frame rate and the pace are named: the defaults are auto
	// for the length and the pace, and 24 frames per second.
	code := runWith([]string{"--plain", repo, "--until", goUntil, "--duration", "60", "--fps", "12", "--pace", "commits"}, &out, &errOut)
	t.Logf("replayed in %v", time.Since(start).Round(time.Millisecond))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if n := strings.Count(out.String(), "\nFRAME ") + 1; n != 720 {
		t.Errorf("%d frames, want 720 (60 seconds at 12 fps)", n)
	}
	if !strings.Contains(out.String(), "\nTOTAL files=3340 commits=12795\n") {
		tail := out.String()
		t.Errorf("unexpected totals: %s", tail[max(0, len(tail)-80):])
	}
	// 261 authors in the summary.
	_, summary, ok := strings.Cut(out.String(), "\nSUMMARY\n")
	if !ok {
		t.Fatal("no summary")
	}
	if n := strings.Count(summary, "AUTHOR "); n != 261 {
		t.Errorf("%d authors in the summary, want 261", n)
	}
}

// TestGoHistoryReferenceChecker runs the benchmark's checker, check_plain.py,
// on the program. Set REPOLAPSE_CHECK_PLAIN to the path of that script (it is
// in repolapse-lab, under benchmarks/2026-12-ergo-open-weight/harness).
//
// The checker starts the program as `uv run skyline.py ARGS`. A stand-in
// `uv` script on the PATH drops the first two arguments and runs repolapse,
// with the length and the pace of the schedule the checker was written for
// (60 seconds, `commits`) in front, so that an argument of the checker wins.
func TestGoHistoryReferenceChecker(t *testing.T) {
	repo := goRepo(t)
	checker := os.Getenv("REPOLAPSE_CHECK_PLAIN")
	if checker == "" {
		t.Skip("REPOLAPSE_CHECK_PLAIN is not set")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in uv is a shell script")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "repolapse")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	uv := "#!/bin/sh\nshift 2\nexec '" + bin + "' --duration 60 --pace commits \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "uv"), []byte(uv), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(python, checker, dir, repo, "--until", goUntil)
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.Output()
	var report struct {
		Hard   map[string]string `json:"hard"`
		Soft   map[string]string `json:"soft"`
		Passed bool              `json:"passed"`
	}
	if jerr := json.Unmarshal(out, &report); jerr != nil {
		t.Fatalf("the checker said: %s (%v, %v)", out, jerr, err)
	}
	for name, verdict := range report.Hard {
		if verdict != "ok" {
			t.Errorf("hard check %s: %s", name, verdict)
		}
	}
	for name, verdict := range report.Soft {
		if verdict != "ok" {
			t.Errorf("soft check %s: %s", name, verdict)
		}
	}
	if !report.Passed {
		t.Errorf("the checker did not pass: %s", out)
	}
}
