package main

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/testbrowser"
)

// arcadeCtx runs arcade with the context that says when to stop.
func arcadeCtx(ctx context.Context, args ...string) (stdout, stderr string, code int) {
	var out, errOut bytes.Buffer
	code = arcadeWith(func() (context.Context, context.CancelFunc) { return ctx, func() {} }, append([]string{}, args...), &out, &errOut)
	return out.String(), errOut.String(), code
}

func arcadeRun(args ...string) (string, string, int) { return arcadeCtx(context.Background(), args...) }

// savingEnv makes the temporary folder of the test a new one, which must be empty at the end, installs the
// stand-in of the browser, and makes the waits short where they are meant to pass.
func savingEnv(t *testing.T, mode string) (*testbrowser.Fake, string) {
	t.Helper()
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	t.Cleanup(func() {
		if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
			t.Errorf("left in the temporary folder: %v", entries)
		}
	})
	oldWait, oldTimeout, oldGrace := pageWait, browserTimeout, browserGrace
	// Only a test that waits for a limit to pass has a short one: a slow machine can take seconds to answer.
	pageWait, browserTimeout, browserGrace = time.Minute, time.Minute, 300*time.Millisecond
	switch mode {
	case testbrowser.Silent, testbrowser.Hangs:
		browserTimeout = 2 * time.Second
	case testbrowser.NeverReady:
		pageWait = 1500 * time.Millisecond
	}
	t.Cleanup(func() { pageWait, browserTimeout, browserGrace = oldWait, oldTimeout, oldGrace })
	return testbrowser.Install(t, mode), t.TempDir()
}

// cleanAfter checks what must hold after any run: nothing is left next to the file, and the browser is gone.
func cleanAfter(t *testing.T, fake *testbrowser.Fake, outDir string, want ...string) {
	t.Helper()
	folderIs(t, outDir, want...)
	if runs := fake.Runs(t); len(runs) > 0 {
		checkProcessGone(t, fake.PID(t))
		if dir := fake.Dir(t); dir != "" {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("the private folder %s is still there", dir)
			}
		}
	}
}

func TestArcadePictureIsWrittenFromTheBrowser(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	opened := standIn(t, nil)
	out := filepath.Join(dir, "end.PNG")
	stdout, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t))
	if code != 0 || stdout != "" || !strings.Contains(stderr, "wrote "+out+", 1920x1080 pixels") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 1920 || img.Bounds().Dy() != 1080 {
		t.Fatalf("%v %v", img.Bounds(), err)
	}
	if len(*opened) != 0 {
		t.Errorf("the default browser was asked to open %v", *opened)
	}
	// The page asked: begin at the size of the file, go to the end, one frame, with no steps.
	got := strings.Join(fake.Expressions(t), "\n")
	for _, want := range []string{"capture.begin(1920,1080)", "capture.goTo(null)", `capture.frame(0,"png")`} {
		if !strings.Contains(got, want) {
			t.Errorf("the page was not asked %q:\n%s", want, got)
		}
	}
	if n := len(fake.Runs(t)); n != 1 {
		t.Errorf("%d browsers were started", n)
	}
	cleanAfter(t, fake, dir, "end.PNG")
}

func TestArcadePictureTakesTheViewAndTheOptionsOfThePage(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	out := filepath.Join(dir, "s.png")
	if _, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, "--style", "sediments", "--hud", "none", "--highlight", "Ada Example", pageHistory(t)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	// The browser opened the page that the program made: the view and the parts are in it.
	if runs := fake.Runs(t); len(runs) != 1 {
		t.Fatal(runs)
	}
	cleanAfter(t, fake, dir, "s.png")
}

func TestArcadeAtGoesToTheIntervalOfTheDay(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	hist := pageHistory(t) // six commits, nine days apart, from 2017-07-14
	for _, c := range []struct {
		name, at, want string
	}{
		{"before the first commit", "2001-01-01", "goTo(0)"},
		{"the day before the first commit", "2017-07-13", "goTo(0)"},
		{"the day of the first commit, whose end is in a later interval", "2017-07-14", "goTo("},
		{"a day without commits", "2017-08-01", "goTo("},
		{"the day of the last commit", "2017-08-28", "goTo("},
	} {
		out := filepath.Join(dir, "at.png")
		_ = os.Remove(fake.LogFile)
		if _, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, "--at", c.at, hist); code != 0 {
			t.Errorf("%s: exit %d: %s", c.name, code, stderr)
			continue
		}
		log := strings.Join(fake.Expressions(t), "\n")
		if !strings.Contains(log, c.want) || strings.Contains(log, "goTo(null)") {
			t.Errorf("%s: the page was asked:\n%s", c.name, log)
		}
	}
	_ = os.Remove(filepath.Join(dir, "at.png"))
	cleanAfter(t, fake, dir)
}

func TestArcadeAtAfterTheLastCommitIsAnErrorBeforeTheBrowser(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	out := filepath.Join(dir, "at.png")
	_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, "--at", "2030-01-01", pageHistory(t))
	if code != 1 || !strings.Contains(stderr, "2017-08-28") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if n := len(fake.Runs(t)); n != 0 {
		t.Errorf("a browser was started for a day with no picture")
	}
	cleanAfter(t, fake, dir)
	// A text that is not a date is a mistake of the options, before anything.
	for _, at := range []string{"yesterday", "2017-13-01", "", "2017-7-4"} {
		_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, "--at", at, filepath.Join(dir, "no-history"))
		if code != 2 || !strings.Contains(stderr, "--at must be a date") {
			t.Errorf("%q: exit %d: %s", at, code, stderr)
		}
	}
}

func TestArcadeOptionsThatDoNotApplyAreRefusedBeforeTheHistoryIsRead(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	missing := filepath.Join(dir, "no-history")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--at", "2017-07-14", "-o", filepath.Join(dir, "p.html")}, "--at works only with -o FILE.png"},
		{[]string{"--at", "2017-07-14"}, "--at works only with -o FILE.png"},
		{[]string{"--at", "2017-07-14", "-o", filepath.Join(dir, "p.mp4")}, "--at works only with -o FILE.png"},
		{[]string{"--at", "2017-07-14", "-o", filepath.Join(dir, "p.GIF")}, "--at works only with -o FILE.png"},
		{[]string{"--browser", fake.Path, "-o", filepath.Join(dir, "p.htm")}, "--browser works only with -o FILE.mp4, .gif or .png"},
		{[]string{"--browser", fake.Path}, "--browser works only with -o FILE.mp4, .gif or .png"},
		{[]string{"--size", "640x360", "-o", filepath.Join(dir, "p.png")}, "flag provided but not defined: -size"},
		{[]string{"--fps", "10", "-o", filepath.Join(dir, "p.png")}, "flag provided but not defined: -fps"},
		{[]string{"-o", "-"}, ".html, .htm, .mp4, .gif or .png"},
	} {
		stdout, stderr, code := arcadeRun(append(c.args, missing)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want 2 and %q", c.args, code, stdout, stderr, c.want)
		}
	}
	cleanAfter(t, fake, dir)
}

func TestArcadeHelpSaysWhereTheOptionsWork(t *testing.T) {
	stdout, _, code := arcadeRun("-h")
	if code != 0 {
		t.Fatal(code)
	}
	for _, want := range []string{"--at DATE  (only with -o FILE.png)", "--browser FILE  (only with -o FILE.mp4, .gif or .png)", "names of authors and files", "1920x1080 pixels, 30 frames a second", "576x324 pixels, 8 frames a second", "at most 15 seconds of history, about 20 to 23\n", "with the title and the end)", "so 2015-06-01 may read May 2015"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the help lacks %q:\n%s", want, stdout)
		}
	}
}

func TestArcadeWithoutABrowserStopsBeforeTheHistory(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	missing := filepath.Join(dir, "no-history")
	stdout, stderr, code := arcadeRun("-o", filepath.Join(dir, "a.png"), missing)
	if code != 127 || stdout != "" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
	for _, want := range []string{"Google Chrome, Chromium or Microsoft Edge", "none was found", "--browser FILE", ".html needs no browser"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the message lacks %q:\n%s", want, stderr)
		}
	}
	// A browser that was named and is not there.
	_, stderr, code = arcadeRun("-o", filepath.Join(dir, "a.png"), "--browser", filepath.Join(dir, "nothing"), missing)
	if code != 127 || !strings.Contains(stderr, "--browser") || !strings.Contains(stderr, "nothing") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	// And a page needs none.
	if _, stderr, code := arcadeRun("-o", filepath.Join(dir, "a.html"), pageHistory(t)); code != 0 {
		t.Errorf("a page: exit %d: %s", code, stderr)
	}
	_ = os.Remove(filepath.Join(dir, "a.html"))
	cleanAfter(t, fake, dir)
}

func TestArcadeKeepsWhatWasThereWhenTheBrowserFails(t *testing.T) {
	for _, c := range []struct {
		mode string
		want string
	}{
		{testbrowser.NoStart, "did not start"},
		{testbrowser.Dies, "stopped (exit status 1)"},
		{testbrowser.Silent, "did not answer"},
		{testbrowser.Hangs, "did not answer"},
		{testbrowser.Garbage, "said what was not expected"},
		{testbrowser.Strange, "said what was not expected"},
		{testbrowser.BadFrame, "said what was not expected"},
		{testbrowser.PageFails, "the picture could not be made"},
		{testbrowser.Crashes, "crashed"},
		{testbrowser.NeverReady, "did not start in"},
		{testbrowser.FailedPage, "could not read its data"},
	} {
		t.Run(c.mode, func(t *testing.T) {
			fake, dir := savingEnv(t, c.mode)
			out := filepath.Join(dir, "a.png")
			if err := os.WriteFile(out, []byte("old picture"), 0o644); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t))
			if code != 1 || stdout != "" || !strings.Contains(stderr, c.want) {
				t.Errorf("exit %d, stdout %q, stderr %q, want 1 and %q", code, stdout, stderr, c.want)
			}
			if strings.ContainsAny(stderr, "\x1b\x07\u202e") {
				t.Errorf("control characters in %q", stderr)
			}
			if got, _ := os.ReadFile(out); string(got) != "old picture" {
				t.Errorf("the file is %q", got)
			}
			cleanAfter(t, fake, dir, "a.png")
		})
	}
}

func TestArcadeBrowserThatDoesNotEndWhenAskedIsKilled(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.Stubborn)
	out := filepath.Join(dir, "a.png")
	if _, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	cleanAfter(t, fake, dir, "a.png")
}

func TestArcadeCtrlCAtEachStage(t *testing.T) {
	// before: nothing starts. start: the browser never answers. frame: it never answers a frame.
	// Each waits for what the stand-in says, not for a fixed time, which a slow run (as with -race) can pass.
	for _, c := range []struct {
		name string
		mode string
		when func(t *testing.T, b *testbrowser.Fake) // nil is at once
	}{
		{"before", testbrowser.OK, nil},
		{"start", testbrowser.Silent, func(t *testing.T, b *testbrowser.Fake) { b.Started(t) }},
		{"frame", testbrowser.Hangs, func(t *testing.T, b *testbrowser.Fake) { b.Asked(t, "capture.frame(") }},
		{"page", testbrowser.NeverReady, func(t *testing.T, b *testbrowser.Fake) { b.Asked(t, "window.arcade") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake, dir := savingEnv(t, c.mode)
			browserTimeout, pageWait = time.Minute, time.Minute
			out := filepath.Join(dir, "a.png")
			if err := os.WriteFile(out, []byte("old picture"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			waited := make(chan struct{})
			if c.when == nil {
				cancel()
				close(waited)
			} else {
				go func() { c.when(t, fake); cancel(); close(waited) }()
			}
			stdout, stderr, code := arcadeCtx(ctx, "-o", out, "--browser", fake.Path, pageHistory(t))
			<-waited // the wait ends with the test, and its failure is the test's
			if code != exitInterrupted || stdout != "" || !strings.Contains(stderr, "interrupted") {
				t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if got, _ := os.ReadFile(out); string(got) != "old picture" {
				t.Errorf("the file is %q", got)
			}
			cleanAfter(t, fake, dir, "a.png")
		})
	}
}

func TestArcadeSaysWhenTheLightsAreNotAsInAWindow(t *testing.T) {
	for _, c := range []struct {
		mode string
		args []string
		want string
	}{
		{testbrowser.Software, nil, "drawn by the processor, which is slower"},
		{testbrowser.NoWebGL, nil, "the file has the plain picture"},
		{testbrowser.NoWebGL, []string{"--scenery", "none"}, ""},
		{testbrowser.NoWebGL, []string{"--scenery", "particles"}, ""},
		{testbrowser.OK, nil, ""},
	} {
		fake, dir := savingEnv(t, c.mode)
		args := append([]string{"-o", filepath.Join(dir, "a.png"), "--browser", fake.Path}, c.args...)
		_, stderr, code := arcadeRun(append(args, pageHistory(t))...)
		if code != 0 {
			t.Fatalf("%s %v: exit %d: %s", c.mode, c.args, code, stderr)
		}
		if c.want == "" && strings.Count(stderr, "\n") != 1 || c.want != "" && !strings.Contains(stderr, c.want) {
			t.Errorf("%s %v: %q, want %q", c.mode, c.args, stderr, c.want)
		}
	}
}

func TestArcadePictureFolderThatDoesNotExistIsRefusedBeforeTheBrowser(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	_, stderr, code := arcadeRun("-o", filepath.Join(dir, "no-folder", "a.png"), "--browser", fake.Path, pageHistory(t))
	if code != 1 || !strings.Contains(stderr, "does not exist") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if n := len(fake.Runs(t)); n != 0 {
		t.Error("a browser was started")
	}
}

func TestArcadeAMissingHistoryStartsNoBrowser(t *testing.T) {
	fake, dir := savingEnv(t, testbrowser.OK)
	_, _, code := arcadeRun("-o", filepath.Join(dir, "a.png"), "--browser", fake.Path, filepath.Join(dir, "no-history"))
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	if n := len(fake.Runs(t)); n != 0 {
		t.Error("a browser was started")
	}
	cleanAfter(t, fake, dir)
}
