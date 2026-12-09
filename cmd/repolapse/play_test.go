package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/testrepo"
)

func TestColorFlag(t *testing.T) {
	r := replayRepo(t)
	for _, v := range []string{"auto", "truecolor", "256", "16", "none"} {
		if code, _, errOut := runCmd(r.Dir, "--plain", "--duration", "1", "--fps", "2", "--color", v); code != 0 {
			t.Errorf("--color %s: exit %d: %s", v, code, errOut)
		}
	}
	code, _, errOut := runCmd(r.Dir, "--plain", "--color", "rainbow")
	if code != 2 || !strings.Contains(errOut, "rainbow") {
		t.Errorf("a bad colour: exit %d, %q", code, errOut)
	}
}

func TestSummaryLineAndDigits(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 12795: "12,795", 1234567: "1,234,567"} {
		if got := groupDigits(n); got != want {
			t.Errorf("groupDigits(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestRepoName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-project")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := repoName(dir); got != "my-project" {
		t.Errorf("repoName = %q", got)
	}
	if got := repoName(dir + "/"); got != "my-project" {
		t.Errorf("repoName with a slash = %q", got)
	}
}

func TestIsTerminalIsFalseForBuffers(t *testing.T) {
	if isTerminal(&bytes.Buffer{}) {
		t.Errorf("a buffer is not a terminal")
	}
	f, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if isTerminal(f) {
		t.Errorf("a file is not a terminal")
	}
}

// TestPlayOnAPseudoTerminal runs the built program under script(1), which
// gives it a terminal, and checks what it writes: one entry to the alternate
// screen, one exit from it, a picture per frame, and the summary line at the
// end. It is skipped where script is missing or works differently.
func TestPlayOnAPseudoTerminal(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("script(1) is not available on this system")
	}
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script is not installed")
	}
	r := testrepo.New(t)
	for i := 0; i < 6; i++ {
		r.Write("src/f"+string(rune('a'+i))+".go", "x")
		r.Commit("commit")
	}

	bin := filepath.Join(t.TempDir(), "repolapse")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	const duration, fps = 2, 5 // 10 frames, then 15 held frames
	args := []string{bin, r.Dir, "--duration", "2", "--fps", "5", "--color", "none"}
	var cmdArgs []string
	if runtime.GOOS == "darwin" {
		cmdArgs = append([]string{"-q", "/dev/null"}, args...)
	} else {
		cmdArgs = []string{"-q", "-c", strings.Join(args, " "), "/dev/null"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script, cmdArgs...)
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("script could not run the program (%v)", err)
	}
	got := string(out)

	if n := strings.Count(got, "\x1b[?1049h"); n != 1 {
		t.Errorf("entered the alternate screen %d times", n)
	}
	if n := strings.Count(got, "\x1b[?1049l"); n != 1 {
		t.Errorf("left the alternate screen %d times", n)
	}
	if want := duration*fps + 3*fps; strings.Count(got, "\x1b[H") != want {
		t.Errorf("%d pictures, want %d", strings.Count(got, "\x1b[H"), want)
	}
	if !strings.Contains(got, "\x1b[?25l") || !strings.Contains(got, "\x1b[?25h") {
		t.Errorf("the cursor was not hidden and shown again")
	}
	if !strings.Contains(got, "6 commits, 1 authors") {
		t.Errorf("no summary line at the end: %q", got[max(0, len(got)-120):])
	}
	if i, j := strings.LastIndex(got, "\x1b[?1049l"), strings.Index(got, "commits,"); j < i {
		t.Errorf("the summary was printed before the screen was left")
	}
}
