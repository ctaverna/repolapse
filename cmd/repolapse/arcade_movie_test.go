package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/testbrowser"
	"github.com/ctaverna/repolapse/internal/testffmpeg"
)

// longHistory writes a history of n commits, enough that --duration auto is more than 15 seconds.
func longHistory(t *testing.T, n int) string {
	t.Helper()
	h := &history.History{Repo: "long"}
	for i := 0; i < n; i++ {
		h.Commits = append(h.Commits, history.Commit{
			Author: []string{"Ada Example", "Bo Sample", "Cy Specimen"}[i%3], CTime: 1_500_000_000 + int64(i)*86400*3, Short: fmt.Sprintf("b%06d", i),
			Date: "2017-07-14", TZ: "Z", Subject: "work on the parser",
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("src/file%d.go", i)}},
		})
	}
	path := filepath.Join(t.TempDir(), "long.json")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := histfile.Encode(f, h, histfile.Meta{Name: "long"}, false); err != nil {
		t.Fatal(err)
	}
	return path
}

// movieEnv installs both stand-ins.
func movieEnv(t *testing.T, browserMode, ffmpegMode string, show int) (*testbrowser.Fake, *testffmpeg.Fake, string) {
	t.Helper()
	fake, dir := savingEnv(t, browserMode)
	fake.Show(t, show)
	return fake, testffmpeg.Install(t, ffmpegMode), dir
}

// settled waits for the goroutines that a run started to end, and fails if some are left.
func settled(t *testing.T, before int) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if runtime.NumGoroutine() <= before {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	buf := make([]byte, 1<<16)
	t.Errorf("%d goroutines, %d before:\n%s", runtime.NumGoroutine(), before, buf[:runtime.Stack(buf, true)])
}

func frameCalls(t *testing.T, fake *testbrowser.Fake) (steps []int, kinds map[string]int) {
	t.Helper()
	kinds = map[string]int{}
	re := regexp.MustCompile(`capture\.frame\((\d+),"(\w+)"\)`)
	for _, e := range fake.Expressions(t) {
		if m := re.FindStringSubmatch(e); m != nil {
			n, _ := strconv.Atoi(m[1])
			steps = append(steps, n)
			kinds[m[2]]++
		}
	}
	return steps, kinds
}

func TestStepsBeforeEachFrame(t *testing.T) {
	// At 30 frames a second a frame is two steps.
	for n := 1; n <= 100; n++ {
		if got := stepsBefore(n, 30); got != 2 {
			t.Fatalf("30 fps, frame %d: %d steps", n, got)
		}
	}
	// At 8 it is 8 or 7, and the error does not add up: after n frames there are round(7.5n) steps.
	var got []int
	total := 0
	for n := 1; n <= 4000; n++ {
		s := stepsBefore(n, 8)
		if s != 7 && s != 8 {
			t.Fatalf("8 fps, frame %d: %d steps", n, s)
		}
		total += s
		if want := (15*n + 1) / 2; total != want { // round half up of 7.5n
			t.Fatalf("after %d frames %d steps, want %d", n, total, want)
		}
		if n <= 6 {
			got = append(got, s)
		}
	}
	if fmt.Sprint(got) != "[8 7 8 7 8 7]" {
		t.Errorf("%v", got)
	}
}

func TestProgressNeverPassesTheEndNorGoesBack(t *testing.T) {
	for _, c := range []struct {
		seconds float64
		fps     int
	}{{10, 8}, {15, 8}, {80, 30}, {600, 30}} {
		foreseen := foreseenFrames(c.seconds, c.fps)
		last := 0
		for n := 1; n < 10*foreseen; n++ {
			share := progressShare(n, foreseen) * 100 / foreseen
			if share > 99 || share < last {
				t.Fatalf("%v: frame %d shows %d after %d", c, n, share, last)
			}
			last = share
		}
	}
}

func TestArcadeMP4HasTheWholeShowAndHoldsTheLastPicture(t *testing.T) {
	before := runtime.NumGoroutine()
	fake, ff, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 12)
	out := filepath.Join(dir, "show.MP4")
	_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t))
	if code != 0 || !strings.Contains(stderr, "wrote "+out+", 1920x1080 pixels, 2.4 s (72 frames)") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	// 12 frames of the show, and the last again for 2 seconds at 30: 60 frames. Nothing was drawn for them.
	data, _ := os.ReadFile(out)
	if !strings.HasPrefix(string(data), "frames=72 ") {
		t.Errorf("ffmpeg was given %q", data)
	}
	steps, kinds := frameCalls(t, fake)
	if len(steps) != 12 || kinds["jpeg"] != 12 {
		t.Fatalf("the page drew %d frames: %v", len(steps), kinds)
	}
	for i, s := range steps {
		if s != 2 {
			t.Errorf("frame %d came after %d steps, want 2", i+1, s)
		}
	}
	log := strings.Join(fake.Expressions(t), "\n")
	if !strings.Contains(log, "capture.begin(1920,1080)") || strings.Contains(log, "goTo") {
		t.Errorf("the show must start at its first step, with no seek:\n%s", log)
	}
	args := strings.Join(ff.Runs(t)[len(ff.Runs(t))-1], " ")
	for _, want := range []string{"-s 1920x1080", "-r 30", "-crf 23 "} {
		if !strings.Contains(args, want) {
			t.Errorf("ffmpeg ran with %q, no %q", args, want)
		}
	}
	folderIs(t, dir, "show.MP4")
	checkProcessGone(t, fake.PID(t))
	settled(t, before)
}

func TestArcadeGIFHasTheWholeShowAtItsOwnSizeAndRate(t *testing.T) {
	before := runtime.NumGoroutine()
	fake, _, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 10)
	testffmpeg.NoFFmpeg(t) // a GIF is written by the program
	out := filepath.Join(dir, "show.gif")
	_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t))
	if code != 0 || !strings.Contains(stderr, "576x324 pixels, 3.2 s (26 frames)") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if g.Config.Width != 576 || g.Config.Height != 324 || g.LoopCount != 0 {
		t.Errorf("%dx%d, loop %d", g.Config.Width, g.Config.Height, g.LoopCount)
	}
	// 10 frames of the show and 16 held, at 8 a second: 26 frames last 3.25 s, in hundredths of a second.
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if total != 325 {
		t.Errorf("the GIF lasts %d hundredths of a second, want 325", total)
	}
	steps, kinds := frameCalls(t, fake)
	if len(steps) != 10 || kinds["png"] != 10 {
		t.Fatalf("%v %v", steps, kinds)
	}
	want := []int{8, 7, 8, 7, 8, 7, 8, 7, 8, 7}
	for i := range want {
		if steps[i] != want[i] {
			t.Errorf("steps %v, want %v", steps, want)
			break
		}
	}
	folderIs(t, dir, "show.gif")
	settled(t, before)
}

func TestArcadeTheSameGIFTwice(t *testing.T) {
	fake, _, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 6)
	a, b := filepath.Join(dir, "a.gif"), filepath.Join(dir, "b.gif")
	for _, out := range []string{a, b} {
		if _, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t)); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
	x, _ := os.ReadFile(a)
	y, _ := os.ReadFile(b)
	if len(x) == 0 || string(x) != string(y) {
		t.Errorf("two runs gave %d and %d bytes that differ", len(x), len(y))
	}
}

func TestArcadeGIFAutoLengthIsCutBeforeThePageIsMade(t *testing.T) {
	fake, _, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 3)
	hist := longHistory(t, 100)
	out := filepath.Join(dir, "a.gif")
	_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, hist)
	if code != 0 || !strings.Contains(stderr, "repolapse: --duration auto would give 36 s of history; a GIF has at most 15 s of it, plus the title and the end (--duration asks for more)\n") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	// A number is used as it is, and an .mp4 has no limit.
	for _, args := range [][]string{{"--duration", "40", "-o", out}, {"-o", filepath.Join(dir, "a.mp4")}} {
		_, stderr, code = arcadeRun(append(append([]string{"--browser", fake.Path}, args...), hist)...)
		if code != 0 || strings.Contains(stderr, "limited") {
			t.Errorf("%v: exit %d: %s", args, code, stderr)
		}
	}
}

func TestArcadeNoBrowserNoFFmpegSaysTheBrowserFirst(t *testing.T) {
	_, _, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 2)
	testffmpeg.NoFFmpeg(t)
	missing := filepath.Join(dir, "no-history")
	_, stderr, code := arcadeRun("-o", filepath.Join(dir, "a.mp4"), missing)
	if code != 127 || !strings.Contains(stderr, "a video needs Google Chrome") || strings.Contains(stderr, "ffmpeg") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	_, stderr, code = arcadeRun("-o", filepath.Join(dir, "a.gif"), missing)
	if code != 127 || !strings.Contains(stderr, "a GIF needs Google Chrome") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestArcadeMP4NeedsFFmpegBeforeTheHistory(t *testing.T) {
	fake, _, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 2)
	testffmpeg.NoFFmpeg(t)
	_, stderr, code := arcadeRun("-o", filepath.Join(dir, "a.mp4"), "--browser", fake.Path, filepath.Join(dir, "no-history"))
	if code != 127 || !strings.Contains(stderr, "needs ffmpeg") || !strings.Contains(stderr, "a .gif needs no ffmpeg") && !strings.Contains(stderr, "A file that ends in .gif needs no ffmpeg") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if n := len(fake.Runs(t)); n != 0 {
		t.Error("a browser was started")
	}
	folderIs(t, dir)
}

func TestArcadeAShowThatNeverEndsIsStopped(t *testing.T) {
	before := runtime.NumGoroutine()
	fake, _, dir := movieEnv(t, testbrowser.OK, testffmpeg.OK, 1<<30)
	old := frameLimit
	frameLimit = func(float64, int) int { return 20 }
	t.Cleanup(func() { frameLimit = old })
	out := filepath.Join(dir, "a.gif")
	_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t))
	if code != 1 || !strings.Contains(stderr, "the show did not end in 20 frames") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	cleanAfter(t, fake, dir)
	settled(t, before)
}

func TestArcadeEitherSideFailingEndsBoth(t *testing.T) {
	for _, c := range []struct {
		name    string
		browser string
		ffmpeg  string
		want    string
	}{
		{"the browser dies half way", testbrowser.Dies, testffmpeg.OK, "stopped (exit status 1)"},
		{"the page crashes half way", testbrowser.Crashes, testffmpeg.OK, "crashed"},
		{"the page throws half way", testbrowser.PageFails, testffmpeg.OK, "the picture could not be made"},
		{"ffmpeg fails at once", testbrowser.OK, testffmpeg.FailEarly, "ffmpeg failed"},
		{"ffmpeg fails when the file is closed", testbrowser.OK, testffmpeg.FailLate, "ffmpeg failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := runtime.NumGoroutine()
			fake, ff, dir := movieEnv(t, c.browser, c.ffmpeg, 400)
			fake.After(t, 3)
			out := filepath.Join(dir, "a.mp4")
			if err := os.WriteFile(out, []byte("old video"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, stderr, code := arcadeRun("-o", out, "--browser", fake.Path, pageHistory(t))
			if code != 1 || !strings.Contains(stderr, c.want) {
				t.Errorf("exit %d, stderr %q, want 1 and %q", code, stderr, c.want)
			}
			if got, _ := os.ReadFile(out); string(got) != "old video" {
				t.Errorf("the file is %q", got)
			}
			cleanAfter(t, fake, dir, "a.mp4")
			checkProcessGone(t, ff.PID(t))
			settled(t, before)
		})
	}
}

func TestArcadeCtrlCDuringTheRecording(t *testing.T) {
	for _, c := range []struct {
		name    string
		browser string
		ffmpeg  string
		show    int
		// when waits for the moment of the Ctrl+C; nil is at once.
		when   func(t *testing.T, b *testbrowser.Fake, f *testffmpeg.Fake)
		format string
	}{
		{"before anything", testbrowser.OK, testffmpeg.OK, 5, nil, "a.mp4"},
		{"while the browser starts", testbrowser.Silent, testffmpeg.OK, 5, browserStarted, "a.mp4"},
		{"while a frame is drawn", testbrowser.Hangs, testffmpeg.OK, 5, frameAsked, "a.mp4"},
		{"while ffmpeg does not read", testbrowser.OK, testffmpeg.Hang, 50, ffmpegStarted, "a.mp4"},
		{"while the file is closed", testbrowser.OK, testffmpeg.SlowClose, 3, ffmpegHasRead, "a.mp4"},
		{"while a GIF is drawn", testbrowser.Hangs, testffmpeg.OK, 5, frameAsked, "a.gif"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := runtime.NumGoroutine()
			fake, ff, dir := movieEnv(t, c.browser, c.ffmpeg, c.show)
			browserTimeout, pageWait = time.Minute, time.Minute
			out := filepath.Join(dir, c.format)
			if err := os.WriteFile(out, []byte("old file"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			waited := make(chan struct{})
			if c.when == nil {
				cancel()
				close(waited)
			} else {
				go func() { c.when(t, fake, ff); cancel(); close(waited) }()
			}
			stdout, stderr, code := arcadeCtx(ctx, "-o", out, "--browser", fake.Path, pageHistory(t))
			<-waited // the wait ends with the test, and its failure is the test's
			if code != exitInterrupted || stdout != "" || !strings.Contains(stderr, "interrupted") {
				t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if got, _ := os.ReadFile(out); string(got) != "old file" {
				t.Errorf("the file is %q", got)
			}
			cleanAfter(t, fake, dir, c.format)
			if len(ff.Runs(t)) > 1 { // the first run lists the encoders
				checkProcessGone(t, ff.PID(t))
			}
			settled(t, before)
		})
	}
}

// The moments of a Ctrl+C: each waits for what the stand-ins say, not for a fixed time, which a slow run (as with
// -race) can pass before the stage is reached.
func browserStarted(t *testing.T, b *testbrowser.Fake, _ *testffmpeg.Fake) { b.Started(t) }
func frameAsked(t *testing.T, b *testbrowser.Fake, _ *testffmpeg.Fake)     { b.Asked(t, "capture.frame(") }
func ffmpegStarted(t *testing.T, _ *testbrowser.Fake, f *testffmpeg.Fake)  { f.Started(t) }
func ffmpegHasRead(t *testing.T, _ *testbrowser.Fake, f *testffmpeg.Fake)  { f.HasRead(t) }

// TestArcadeCtrlCWhileThePageWorksEndsAtOnce stops a run while the page draws a frame, with a browser that would not end
// when asked, as one whose page is at work: the command ends within a second, not after the grace given to a browser
// that is asked to end, and leaves no browser, no profile and no temporary file (R6.2).
func TestArcadeCtrlCWhileThePageWorksEndsAtOnce(t *testing.T) {
	for _, format := range []string{"a.png", "a.gif", "a.mp4"} {
		t.Run(format, func(t *testing.T) {
			before := runtime.NumGoroutine()
			fake, ff, dir := movieEnv(t, testbrowser.Busy, testffmpeg.OK, 5)
			browserTimeout, pageWait, browserGrace = time.Minute, time.Minute, 3*time.Second // the grace of a real run
			out := filepath.Join(dir, format)
			if err := os.WriteFile(out, []byte("old file"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var stopped time.Time
			waited := make(chan struct{})
			go func() { fake.Asked(t, "capture.frame("); stopped = time.Now(); cancel(); close(waited) }()
			_, stderr, code := arcadeCtx(ctx, "-o", out, "--browser", fake.Path, pageHistory(t))
			took := time.Since(stopped)
			<-waited
			if code != exitInterrupted || !strings.Contains(stderr, "interrupted") {
				t.Errorf("exit %d, stderr %q", code, stderr)
			}
			if took > time.Second {
				t.Errorf("the command took %v to end after Ctrl+C", took)
			}
			if got, _ := os.ReadFile(out); string(got) != "old file" {
				t.Errorf("the file is %q", got)
			}
			cleanAfter(t, fake, dir, format)
			if len(ff.Runs(t)) > 1 {
				checkProcessGone(t, ff.PID(t))
			}
			settled(t, before)
		})
	}
}

// TestArcadePictureEncodingStopsAtCtrlC: the encoding of a picture, which takes seconds at 1920x1080, stops at its next
// write once the context has ended, instead of going on to the end (R6.2).
func TestArcadePictureEncodingStopsAtCtrlC(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for i := range img.Pix {
		img.Pix[i] = byte(i*7919 + i/13)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	sink := &pngSink{w: ctxWriter{ctx, &out}}
	_ = sink.Add(img, img.Bounds())
	start := time.Now()
	if err := sink.Close(); !errors.Is(err, context.Canceled) {
		t.Errorf("the encoding ended with %v", err)
	}
	if took := time.Since(start); took > 500*time.Millisecond || out.Len() > 0 {
		t.Errorf("it went on for %v and wrote %d bytes", took, out.Len())
	}
}
