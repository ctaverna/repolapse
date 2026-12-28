package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/browser"
	"github.com/ctaverna/repolapse/internal/out/mp4"
	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/testbrowser"
	"github.com/ctaverna/repolapse/internal/testffmpeg"
)

func TestMain(m *testing.M) {
	testbrowser.Main() // first: it runs only for the arguments of a browser
	testffmpeg.Main()
	// A test never starts a browser that it did not name: one that is found by itself is not looked for.
	lookForBrowser = func(override string) (string, error) {
		if override == "" {
			return "", browser.ErrNotFound
		}
		return browser.Find(override)
	}
	os.Exit(m.Run())
}

// folderIs says what a folder holds.
func folderIs(t *testing.T, dir string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := names(t, dir); !slices.Equal(got, want) {
		t.Errorf("the folder holds %v, want %v", got, want)
	}
}

func TestMP4NeedsFFmpegBeforeAnythingElse(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "a.mp4")
	missing := filepath.Join(dir, "no-such-history")

	testffmpeg.NoFFmpeg(t)
	stdout, stderr, code := terminal(t, "-o", out, missing)
	if code != 127 || stdout != "" {
		t.Errorf("no ffmpeg: exit %d, output %q", code, stdout)
	}
	for _, want := range []string{"ffmpeg", "not found", ffmpegAdvice(runtime.GOOS), "needs nothing"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("no ffmpeg: the message does not say %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "no-such-history") {
		t.Errorf("the history was read before ffmpeg was looked for:\n%s", stderr)
	}

	f := testffmpeg.Install(t, testffmpeg.NoX264)
	_, stderr, code = terminal(t, "-o", out, missing)
	if code != 127 || !strings.Contains(stderr, "libx264") || !strings.Contains(stderr, "needs nothing") || strings.Contains(stderr, "no-such-history") {
		t.Errorf("no libx264: exit %d:\n%s", code, stderr)
	}
	if runs := f.Runs(t); len(runs) != 1 {
		t.Errorf("ffmpeg was run %d times, want once, for the list of encoders", len(runs))
	}

	testffmpeg.Install(t, testffmpeg.BrokenList)
	_, stderr, code = terminal(t, "-o", out, missing)
	if code != 1 || !strings.Contains(stderr, "cannot list the encoders") {
		t.Errorf("broken ffmpeg: exit %d:\n%s", code, stderr)
	}
	// Nothing was made.
	folderIs(t, dir)

	// A GIF does not look for ffmpeg at all.
	testffmpeg.NoFFmpeg(t)
	src := historyFile(t, recordHistory(4, 80))
	if _, stderr, code := terminal(t, "-o", filepath.Join(dir, "a.gif"), "--duration", "1", "--fps", "2", src); code != 0 {
		t.Errorf("a GIF without ffmpeg: exit %d: %s", code, stderr)
	}
}

func TestFFmpegAdviceForEachSystem(t *testing.T) {
	for goos, want := range map[string]string{
		"darwin": "brew install ffmpeg", "windows": "scoop install ffmpeg", "linux": "apt install ffmpeg", "freebsd": "ffmpeg.org",
	} {
		if got := ffmpegAdvice(goos); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not say %q", goos, got, want)
		}
	}
	if !strings.Contains(ffmpegAdvice("windows"), "winget") || !strings.Contains(ffmpegAdvice("linux"), "dnf") {
		t.Error("the advice for Windows or Linux is missing a way")
	}
}

func TestMP4SizesAndRates(t *testing.T) {
	testffmpeg.NoFFmpeg(t) // a usage error comes before the search for ffmpeg
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--size", "1281x720"}, "both sides even"},
		{[]string{"--size", "1280x721"}, "both sides even"},
		{[]string{"--size", "641x385"}, "both sides even"},
		{[]string{"--fps", "61"}, "--fps must be from 1 to 60"},
		{[]string{"--fps", "0"}, "--fps must be from 1 to 60"},
		{[]string{"--size", "3842x2160"}, "at most 3840"},
	} {
		_, stderr, code := terminal(t, append([]string{"-o", filepath.Join(dir, "a.mp4")}, append(tc.args, src)...)...)
		if code != 2 || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d:\n%s", tc.args, code, stderr)
		}
	}
	// What a GIF takes, an MP4 does not: an odd side, and no more than 50 a second.
	for _, args := range [][]string{{"--size", "801x449"}, {"--fps", "50"}} {
		out := filepath.Join(dir, "odd.gif")
		if _, stderr, code := terminal(t, append([]string{"-o", out, "--duration", "1"}, append(args, src)...)...); code != 0 {
			t.Errorf("a GIF with %v: exit %d: %s", args, code, stderr)
		}
	}
	// And the other way: 60 a second is fine for an MP4.
	testffmpeg.Install(t, testffmpeg.OK)
	if _, stderr, code := terminal(t, "-o", filepath.Join(dir, "sixty.mp4"), "--size", "640x384", "--fps", "60", "--duration", "0.1", src); code != 0 {
		t.Errorf("an MP4 at 60 frames a second: exit %d: %s", code, stderr)
	}
}

func TestMP4IsWrittenByFFmpegAndRenamed(t *testing.T) {
	f := testffmpeg.Install(t, testffmpeg.OK)
	src := historyFile(t, recordHistory(8, 80))
	dir := t.TempDir()
	out := filepath.Join(dir, "demo.MP4")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--duration", "2", "--fps", "5", src)
	if code != 0 || stdout != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	// 10 frames and the hold of 3 seconds: every one, once.
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("frames=25 bytes=%d\n", 25*640*384*4); string(data) != want {
		t.Errorf("ffmpeg got %q, want %q", data, want)
	}
	folderIs(t, dir, "demo.MP4")

	runs := f.Runs(t)
	if len(runs) != 2 {
		t.Fatalf("ffmpeg was run %d times: %q", len(runs), runs)
	}
	args := runs[1]
	temp := strings.TrimPrefix(args[len(args)-1], "file:")
	if filepath.Dir(temp) != dir || filepath.Base(temp) == "demo.MP4" {
		t.Errorf("ffmpeg wrote %q, which is not a temporary file next to the output", temp)
	}
	want := mp4.Args(mp4.Options{Width: 640, Height: 384, FPS: 5, Output: temp})
	if !slices.Equal(args, want) {
		t.Errorf("arguments %q\nwant %q", args, want)
	}
	if i := slices.Index(args, "-crf"); i < 0 || args[i+1] != "20" {
		t.Errorf("the terminal must keep -crf 20: %q", args)
	}
	if !strings.Contains(stderr, "wrote "+out+", 640x384 pixels, 5.0 s, "+humanSize(int64(len(data)))) {
		t.Errorf("the line about the file:\n%s", stderr)
	}
}

func TestMP4DefaultsAre1080pAnd24(t *testing.T) {
	f := testffmpeg.Install(t, testffmpeg.OK)
	src := historyFile(t, recordHistory(4, 80))
	out := filepath.Join(t.TempDir(), "d.mp4")
	if _, stderr, code := terminal(t, "-o", out, "--duration", "1", "--fps", "1", src); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if a := f.Runs(t)[1]; !slices.Contains(a, "1920x1080") {
		t.Errorf("the size is not 1080p: %q", a)
	}
	// The rate, with a small picture, so that there are not many frames.
	f = testffmpeg.Install(t, testffmpeg.OK)
	if _, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--duration", "0.1", src); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	a := f.Runs(t)[1]
	if i := slices.Index(a, "-r"); i < 0 || a[i+1] != "24" {
		t.Errorf("the rate is not 24: %q", a)
	}
}

func TestAutoDurationIsNotCutForAnMP4(t *testing.T) {
	testffmpeg.Install(t, testffmpeg.OK)
	long := recordHistory(300, 112)
	auto := replay.AutoSeconds(long.Commits)
	if auto <= 20 {
		t.Fatalf("the test history gives %v s", auto)
	}
	src := historyFile(t, long)
	out := filepath.Join(t.TempDir(), "long.mp4")
	_, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--fps", "1", src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.Contains(stderr, "limited") || !strings.Contains(stderr, fmt.Sprintf("replay: %g s (auto)", auto)) {
		t.Errorf("the length was changed:\n%s", stderr)
	}
	data, _ := os.ReadFile(out)
	if want := fmt.Sprintf("frames=%d ", int(auto)+3); !strings.HasPrefix(string(data), want) {
		t.Errorf("ffmpeg got %q, want %q (the length and a hold of 3 seconds)", data, want)
	}
}

func TestWhenFFmpegFailsTheErrorIsItsOwn(t *testing.T) {
	src := historyFile(t, recordHistory(8, 80))
	for _, mode := range []string{testffmpeg.FailEarly, testffmpeg.FailLate, testffmpeg.NoisyFail} {
		testffmpeg.Install(t, mode)
		dir := t.TempDir()
		out := filepath.Join(dir, "demo.mp4")
		if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--duration", "10", "--fps", "10", src)
		if code != 1 || stdout != "" {
			t.Errorf("%s: exit %d: %s", mode, code, stderr)
		}
		want := map[string]string{testffmpeg.FailEarly: "boom: bad thing", testffmpeg.FailLate: "Conversion failed!", testffmpeg.NoisyFail: "last words"}[mode]
		if !strings.Contains(stderr, "ffmpeg failed") || !strings.Contains(stderr, want) {
			t.Errorf("%s: the message does not say what ffmpeg said (%q):\n%s", mode, want, stderr)
		}
		for _, bad := range []string{"broken pipe", "closed", "\x1b", "\x07", "\u202e"} {
			if strings.Contains(stderr, bad) {
				t.Errorf("%s: the message holds %q:\n%q", mode, bad, stderr)
			}
		}
		if data, _ := os.ReadFile(out); string(data) != "old" {
			t.Errorf("%s: the old file was changed", mode)
		}
		folderIs(t, dir, "demo.mp4")
	}
}

func TestNoisyFFmpegDoesNotBlockTheRecording(t *testing.T) {
	testffmpeg.Install(t, testffmpeg.Noisy)
	src := historyFile(t, recordHistory(8, 80))
	out := filepath.Join(t.TempDir(), "n.mp4")
	if _, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--duration", "2", "--fps", "5", src); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestCtrlCStopsFFmpegAndRemovesTheFile(t *testing.T) {
	src := historyFile(t, recordHistory(8, 80))

	// While the program draws: ffmpeg reads nothing, so the write blocks until
	// ffmpeg is killed.
	f := testffmpeg.Install(t, testffmpeg.Hang)
	dir := t.TempDir()
	out := filepath.Join(dir, "demo.mp4")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	var stderr string
	go func() {
		var code int
		_, stderr, code = terminalCtx(t, ctx, "-o", out, "--size", "640x384", "--duration", "2", "--fps", "5", src)
		done <- code
	}()
	// Ctrl+C once the stand-in has started, not after a fixed time, which a slow run (as with -race) can pass
	// before ffmpeg is there.
	f.Started(t)
	cancel()
	select {
	case code := <-done:
		if code != exitInterrupted || !strings.Contains(stderr, "interrupted") {
			t.Errorf("exit %d: %s", code, stderr)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("Ctrl+C does not end the recording")
	}
	checkProcessGone(t, f.PID(t))
	if data, _ := os.ReadFile(out); string(data) != "old" {
		t.Error("the old file was changed")
	}
	folderIs(t, dir, "demo.mp4")

	// While ffmpeg lives and takes frames: stopped from the loop.
	f = testffmpeg.Install(t, testffmpeg.OK)
	for _, n := range []int{2, 8, 20} {
		_, stderr, code := terminalCtx(t, &stopsAfter{Context: context.Background(), n: n}, "-o", out, "--size", "640x384", "--duration", "2", "--fps", "5", src)
		if code != exitInterrupted {
			t.Errorf("after %d checks: exit %d: %s", n, code, stderr)
		}
		checkProcessGone(t, f.PID(t))
		folderIs(t, dir, "demo.mp4")
	}
}

func TestCtrlCBeforeFFmpegIsFound(t *testing.T) {
	testffmpeg.Install(t, testffmpeg.OK)
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, stderr, code := terminalCtx(t, ctx, "-o", filepath.Join(dir, "a.mp4"), src)
	if code != exitInterrupted {
		t.Errorf("exit %d: %s", code, stderr)
	}
	folderIs(t, dir)
}

func TestOutputNamesForFFmpeg(t *testing.T) {
	f := testffmpeg.Install(t, testffmpeg.OK)
	src := historyFile(t, recordHistory(4, 80))
	names := []string{"-dash.mp4", "with space.mp4", "100%.mp4", "%05d.mp4", "it's.mp4", "漢字.mp4", "a;b&c$d`e`.mp4"}
	folder := "-folder 50% 'x'"
	if runtime.GOOS != "windows" { // these are not valid in a name there
		names = append(names, "co:lon.mp4", "file:x.mp4", `"quoted".mp4`, "pipe|name.mp4")
		folder = "-folder: 50% 'x' \"y\""
	}
	dir := filepath.Join(t.TempDir(), folder)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		out := filepath.Join(dir, name)
		if _, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--duration", "1", "--fps", "2", src); code != 0 {
			t.Errorf("%q: exit %d: %s", name, code, stderr)
			continue
		}
		if data, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(data), "frames=8 ") {
			t.Errorf("%q: %q, %v", name, data, err)
		}
	}
	folderIs(t, dir, names...)
	for _, run := range f.Runs(t) {
		if slices.Contains(run, "-encoders") {
			continue
		}
		last := run[len(run)-1]
		if !strings.HasPrefix(last, "file:") || filepath.Dir(strings.TrimPrefix(last, "file:")) != dir {
			t.Errorf("the output argument is %q", last)
		}
	}
	// A relative name that starts with a dash, from the folder.
	t.Chdir(dir)
	if _, stderr, code := terminal(t, "-o", "-rel.mp4", "--size", "640x384", "--duration", "1", "--fps", "2", src); code != 0 {
		t.Errorf("a relative name: exit %d: %s", code, stderr)
	}
}

// ---- with the real ffmpeg -----------------------------------------------

// ffprobe runs ffprobe and gives the fields of the first video stream.
func ffprobe(t *testing.T, path string) map[string]string {
	t.Helper()
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return nil
	}
	out, err := exec.Command(probe, "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries",
		"stream=codec_name,width,height,pix_fmt,r_frame_rate,avg_frame_rate,nb_read_frames,color_space,color_primaries,color_transfer,color_range",
		"-of", "default=noprint_wrappers=1", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v\n%s", err, out)
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			fields[k] = v
		}
	}
	return fields
}

func TestRealFFmpeg(t *testing.T) {
	if _, err := mp4.Find(context.Background()); err != nil {
		t.Skipf("no usable ffmpeg: %v", err)
	}
	h := recordHistory(10, 80)
	src := historyFile(t, h)
	dir := t.TempDir()
	out := filepath.Join(dir, "-real: file %d.mp4")
	if runtime.GOOS == "windows" {
		out = filepath.Join(dir, "-real file %d.mp4")
	}
	_, stderr, code := terminal(t, "-o", out, "--size", "640x384", "--duration", "1", "--fps", "5", "--pace", "commits", src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	folderIs(t, dir, filepath.Base(out))

	if fields := ffprobe(t, out); fields != nil {
		// 5 frames and the hold of 3 seconds at 5 a second.
		want := map[string]string{
			"codec_name": "h264", "width": "640", "height": "384", "pix_fmt": "yuv420p", "r_frame_rate": "5/1",
			"avg_frame_rate": "5/1", "nb_read_frames": "20", "color_space": "bt709", "color_primaries": "bt709",
			"color_transfer": "bt709", "color_range": "tv",
		}
		for k, v := range want {
			if fields[k] != v {
				t.Errorf("%s is %q, want %q", k, fields[k], v)
			}
		}
	}

	// The first picture, decoded, is close to the one drawn.
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(ffmpeg, "-v", "error", "-i", out, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 640*384*3 {
		t.Fatalf("the decoded frame has %d bytes", len(raw))
	}
	want := firstFrame(t, src, 640, 384, 5, 5)
	var sum int
	for i := 0; i < 640*384; i++ {
		for c := 0; c < 3; c++ {
			d := int(raw[3*i+c]) - int(want.Pix[4*i+c])
			sum += max(d, -d)
		}
	}
	if mean := float64(sum) / float64(640*384*3); mean > 4 {
		t.Errorf("the first frame is %.1f levels from the picture on average", mean)
	}
}

// firstFrame is the picture of the first step of the replay of a history file.
func firstFrame(t *testing.T, src string, w, h, fps, frames int) *image.RGBA {
	t.Helper()
	hist, meta, err := decodeHistory(src)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := raster.NewLayout(w, h)
	if err != nil {
		t.Fatal(err)
	}
	p, err := raster.NewPainter(layout)
	if err != nil {
		t.Fatal(err)
	}
	rp := replay.New(hist, meta.Name, replay.Timing{Frames: frames, Pace: replay.PaceCommits}, fps)
	rp.SetSize(layout.Cols, layout.Rows)
	if _, err := p.Paint(rp.Grid(1)); err != nil {
		t.Fatal(err)
	}
	return p.Image()
}
