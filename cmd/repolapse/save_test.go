package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	stdgif "image/gif"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/replay"
)

// recordHistory is a history made in code: weeks weeks, one commit each
// week and a half, with a few authors and files.
func recordHistory(commits int, weekHours int) *history.History {
	h := &history.History{}
	start := time.Date(2020, 1, 6, 10, 0, 0, 0, time.UTC)
	authors := []string{"Ada", "Grace", "Linus"}
	for i := 0; i < commits; i++ {
		when := start.Add(time.Duration(i*weekHours) * time.Hour)
		c := history.Commit{
			Hash: fmt.Sprintf("%040x", i+1), Short: fmt.Sprintf("%07x", i+1),
			Author: authors[i%len(authors)], Date: when.Format("2006-01-02"),
			Hour: float64(when.Hour()), TZ: "Z", CTime: when.Unix(),
			Subject: fmt.Sprintf("Change %d", i+1),
		}
		c.Changes = append(c.Changes, history.Change{Status: 'A', Path: fmt.Sprintf("dir%d/file%d.go", i%5, i)})
		if i > 2 {
			c.Changes = append(c.Changes, history.Change{Status: 'M', Path: fmt.Sprintf("dir%d/file%d.go", (i-3)%5, i-3)})
		}
		h.Commits = append(h.Commits, c)
	}
	return h
}

// historyFile writes a history file and gives its path.
func historyFile(t *testing.T, h *history.History) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "demo.json")
	var buf bytes.Buffer
	if err := histfile.Encode(&buf, h, histfile.Meta{Name: "demo"}, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// terminal runs the command and gives the standard output, the standard error
// and the exit status.
func terminal(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return terminalCtx(t, context.Background(), args...)
}

// terminalCtx runs the command with the context that says when to stop.
func terminalCtx(t *testing.T, ctx context.Context, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := terminalWith(func() (context.Context, context.CancelFunc) { return ctx, func() {} }, args, &out, &errOut)
	return out.String(), errOut.String(), code
}

// names lists a folder, sorted.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out
}

func decodeFile(t *testing.T, path string) (*stdgif.GIF, []*image.RGBA) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	g, err := stdgif.DecodeAll(f)
	if err != nil {
		t.Fatalf("the standard library cannot decode %s: %v", path, err)
	}
	screen := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	var shown []*image.RGBA
	for _, fr := range g.Image {
		draw.Draw(screen, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		c := image.NewRGBA(screen.Rect)
		copy(c.Pix, screen.Pix)
		shown = append(shown, c)
	}
	return g, shown
}

func TestSaveWritesAGIFOfTheReplay(t *testing.T) {
	src := historyFile(t, recordHistory(12, 80))
	out := filepath.Join(t.TempDir(), "demo.gif")
	stdout, stderr, code := terminal(t, "-o", out, "--duration", "3", "--fps", "4", "--pace", "commits", "--style", "treemap", src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if stdout != "" {
		t.Errorf("the standard output is not empty: %q", stdout)
	}
	if !strings.Contains(stderr, "wrote "+out+", 800x448 pixels, 6.0 s,") {
		t.Errorf("no line about the file:\n%s", stderr)
	}
	if info, err := os.Stat(out); err != nil || !strings.HasSuffix(strings.TrimSpace(stderr), ", "+humanSize(info.Size())) {
		t.Errorf("the weight is not the size of the file (%v):\n%s", err, stderr)
	}
	g, shown := decodeFile(t, out)
	if g.Config.Width != 800 || g.Config.Height != 448 {
		t.Errorf("the GIF is %dx%d, want 800x448", g.Config.Width, g.Config.Height)
	}

	// The frames are the ones of the replay, each once and in order: 3 seconds
	// and the hold of 3 seconds, at 4 frames a second.
	h, meta, err := decodeHistory(src)
	if err != nil {
		t.Fatal(err)
	}
	look, err := replay.ParseLook("treemap", "", "")
	if err != nil {
		t.Fatal(err)
	}
	layout, err := raster.NewLayout(800, 448)
	if err != nil {
		t.Fatal(err)
	}
	painter, err := raster.NewPainter(layout)
	if err != nil {
		t.Fatal(err)
	}
	rp := replay.New(h, meta.Name, replay.Timing{Frames: 12, Pace: replay.PaceCommits}, 4)
	rp.SetLook(look)
	rp.SetSize(layout.Cols, layout.Rows)
	if rp.Steps() != 24 {
		t.Fatalf("the replay has %d steps, want 24", rp.Steps())
	}
	k := -1
	var prev []byte
	for step := 1; step <= rp.Steps(); step++ {
		if _, err := painter.Paint(rp.Grid(step)); err != nil {
			t.Fatal(err)
		}
		if prev == nil || !bytes.Equal(prev, painter.Image().Pix) {
			k++
			prev = bytes.Clone(painter.Image().Pix)
		}
		if k >= len(shown) {
			t.Fatalf("step %d: the GIF has only %d frames", step, len(shown))
		}
		if !sameColours(shown[k], painter.Image()) {
			// A frame with more than 255 colours is reduced: the picture has to
			// be close, not equal.
			if d := worstDifference(shown[k], painter.Image()); d > 24 {
				t.Fatalf("step %d: frame %d of the GIF is %d levels from the replay", step, k, d)
			}
		}
	}
	if k+1 != len(shown) {
		t.Errorf("the GIF has %d frames, the replay %d different ones", len(shown), k+1)
	}
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if total != 600 {
		t.Errorf("the delays add up to %d hundredths, want 600 (24 steps at 4 a second)", total)
	}
}

func decodeHistory(path string) (*history.History, histfile.Meta, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, histfile.Meta{}, err
	}
	defer func() { _ = f.Close() }()
	return histfile.Decode(f, 0)
}

func sameColours(a, b *image.RGBA) bool {
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
			return false
		}
	}
	return true
}

func worstDifference(a, b *image.RGBA) int {
	worst := 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := 0; c < 3; c++ {
			d := int(a.Pix[i+c]) - int(b.Pix[i+c])
			worst = max(worst, max(d, -d))
		}
	}
	return worst
}

func TestSaveGivesTheSameBytesTwice(t *testing.T) {
	src := historyFile(t, recordHistory(15, 100))
	dir := t.TempDir()
	var files [][]byte
	for i := 0; i < 3; i++ {
		out := filepath.Join(dir, fmt.Sprintf("%d.gif", i))
		if _, stderr, code := terminal(t, "-o", out, "--duration", "2", "--fps", "5", "--style", "petri", src); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, data)
	}
	if !bytes.Equal(files[0], files[1]) || !bytes.Equal(files[0], files[2]) {
		t.Error("the same input gave different files")
	}
}

func TestSaveSizes(t *testing.T) {
	src := historyFile(t, recordHistory(6, 80))
	for _, tc := range []struct {
		size string
		w, h int
	}{{"640x384", 640, 384}, {"square", 1080, 1080}, {"720P", 1280, 720}, {"700x400", 700, 400}} {
		out := filepath.Join(t.TempDir(), "s.gif")
		if _, stderr, code := terminal(t, "-o", out, "--duration", "1", "--fps", "2", "--size", tc.size, src); code != 0 {
			t.Fatalf("--size %s: exit %d: %s", tc.size, code, stderr)
		}
		g, shown := decodeFile(t, out)
		if g.Config.Width != tc.w || g.Config.Height != tc.h || shown[0].Rect.Dx() != tc.w || shown[0].Rect.Dy() != tc.h {
			t.Errorf("--size %s: the GIF is %dx%d, want %dx%d", tc.size, g.Config.Width, g.Config.Height, tc.w, tc.h)
		}
	}
}

func TestSaveRefusesWhatItCannotDo(t *testing.T) {
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	gifPath := filepath.Join(dir, "a.gif")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"standard output", []string{"-o", "-", src}, ".mp4, .gif or .png"},
		{"empty -o", []string{"-o", "", src}, ".mp4, .gif or .png"},
		{"no extension", []string{"-o", filepath.Join(dir, "a"), src}, ".mp4, .gif or .png"},
		{"other extension", []string{"-o", filepath.Join(dir, "a.webm"), src}, ".mp4, .gif or .png"},
		{"page", []string{"-o", filepath.Join(dir, "a.html"), src}, ".mp4, .gif or .png"},
		{"no repository", []string{"-o", gifPath}, "usage"},
		{"two repositories", []string{"-o", gifPath, src, src}, "usage"},
		{"color", []string{"-o", gifPath, "--color", "none", src}, "--color works only without -o"},
		{"plain", []string{"-o", gifPath, "--plain", src}, "--plain works only without -o"},
		{"size name", []string{"-o", gifPath, "--size", "huge", src}, "--size must look like"},
		{"size one side", []string{"-o", gifPath, "--size", "800", src}, "--size must look like"},
		{"size sign", []string{"-o", gifPath, "--size", "+800x448", src}, "--size must look like"},
		{"size space", []string{"-o", gifPath, "--size", "800 x 448", src}, "--size must look like"},
		{"size small", []string{"-o", gifPath, "--size", "639x384", src}, "640x384"},
		{"size flat", []string{"-o", gifPath, "--size", "3840x100", src}, "at least 80x24 cells"},
		{"size large", []string{"-o", gifPath, "--size", "3841x2160", src}, "at most 3840"},
		{"size huge number", []string{"-o", gifPath, "--size", "99999999999999999999x5", src}, "at most 3840"},
		{"size zero", []string{"-o", gifPath, "--size", "0x0", src}, "at least 1 pixel"},
		{"fps zero", []string{"-o", gifPath, "--fps", "0", src}, "--fps must be from 1 to 50"},
		{"fps high", []string{"-o", gifPath, "--fps", "51", src}, "--fps must be from 1 to 50"},
		{"fps negative", []string{"-o", gifPath, "--fps", "-3", src}, "--fps must be from 1 to 50"},
		{"duration zero", []string{"-o", gifPath, "--duration", "0", src}, "--duration must be positive"},
		{"duration negative", []string{"-o", gifPath, "--duration", "-4", src}, "--duration must be positive"},
		{"duration word", []string{"-o", gifPath, "--duration", "soon", src}, "invalid value"},
		{"duration far", []string{"-o", gifPath, "--duration", "1e18", src}, "too long"},
		{"duration infinite", []string{"-o", gifPath, "--duration", "inf", src}, "--duration must be positive"},
		{"pace", []string{"-o", gifPath, "--pace", "fast", src}, "unknown pace"},
		{"style", []string{"-o", gifPath, "--style", "pie", src}, "unknown style"},
		{"filter", []string{"-o", gifPath, "--only", "[", src}, "only"},
	}
	for _, tc := range tests {
		stdout, stderr, code := terminal(t, tc.args...)
		if code != 2 {
			t.Errorf("%s: exit %d, want 2: %s", tc.name, code, stderr)
		}
		if !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: the message does not say %q:\n%s", tc.name, tc.want, stderr)
		}
		if stdout != "" {
			t.Errorf("%s: the standard output is %q", tc.name, stdout)
		}
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("files were left: %v", got)
	}
}

func TestSaveAcceptsTheLimits(t *testing.T) {
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--fps", "1"}, {"--fps", "50"}, {"--size", "640x384"}, {"--size", "1281x721"}, {"--size", "vertical"},
	} {
		out := filepath.Join(dir, "l.GIF") // any case
		a := append([]string{"-o", out, "--duration", "1"}, args...)
		if _, stderr, code := terminal(t, append(a, src)...); code != 0 {
			t.Errorf("%v: exit %d: %s", args, code, stderr)
		}
	}
}

func TestSaveAcceptsFlagsAfterTheRepository(t *testing.T) {
	src := historyFile(t, recordHistory(4, 80))
	out := filepath.Join(t.TempDir(), "x.gif")
	if _, stderr, code := terminal(t, src, "--duration", "1", "--fps", "2", "-o", out); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}
}

func TestSaveKeepsTheOptionsOfTheReplay(t *testing.T) {
	// A window does not apply to a history file, a highlight that no author
	// has is refused: the same as for the other commands.
	src := historyFile(t, recordHistory(4, 80))
	out := filepath.Join(t.TempDir(), "x.gif")
	_, stderr, code := terminal(t, "-o", out, "--since", "2020-01-01", src)
	if code != 1 || !strings.Contains(stderr, "--since") {
		t.Errorf("--since on a file: exit %d: %s", code, stderr)
	}
	_, stderr, code = terminal(t, "-o", out, "--highlight", "Nobody", src)
	if code != 1 || !strings.Contains(stderr, "Nobody") {
		t.Errorf("--highlight: exit %d: %s", code, stderr)
	}
	_, stderr, code = terminal(t, "-o", out, "--duration", "1", "--fps", "2", "--highlight", "grace", "--hud", "none", "--only", "dir1/**", src)
	if code != 0 || !strings.Contains(stderr, "filter:") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if got := names(t, filepath.Dir(out)); !slices.Equal(got, []string{"x.gif"}) {
		t.Errorf("files: %v", got)
	}
}

func TestSaveRefusesAPlaceItCannotWriteBeforeReadingTheHistory(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-folder", "a.gif")
	_, stderr, code := terminal(t, "-o", missing, filepath.Join(dir, "no-such-history"))
	if code != 1 || !strings.Contains(stderr, "does not exist") || strings.Contains(stderr, "no-such-history") {
		t.Errorf("missing folder: exit %d: %s", code, stderr)
	}
	folder := filepath.Join(dir, "folder.gif")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = terminal(t, "-o", folder, filepath.Join(dir, "no-such-history"))
	if code != 1 || !strings.Contains(stderr, "is a folder") || strings.Contains(stderr, "no-such-history") {
		t.Errorf("a folder: exit %d: %s", code, stderr)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"folder.gif"}) {
		t.Errorf("files: %v", got)
	}
}

func TestSaveReplacesAFileAndKeepsItAfterAnError(t *testing.T) {
	src := historyFile(t, recordHistory(5, 80))
	dir := t.TempDir()
	out := filepath.Join(dir, "demo.gif")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	// An error while the history is read: the file is as it was.
	_, stderr, code := terminal(t, "-o", out, filepath.Join(dir, "missing.json"))
	if code != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if data, _ := os.ReadFile(out); string(data) != "old" {
		t.Errorf("the file was changed: %q", data)
	}
	// An error found after the history is read.
	_, stderr, code = terminal(t, "-o", out, "--highlight", "Nobody", src)
	if code != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if data, _ := os.ReadFile(out); string(data) != "old" {
		t.Errorf("the file was changed: %q", data)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"demo.gif"}) {
		t.Errorf("files left: %v", got)
	}

	// Success replaces it.
	if _, stderr, code = terminal(t, "-o", out, "--duration", "1", "--fps", "2", src); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	data, _ := os.ReadFile(out)
	if !bytes.HasPrefix(data, []byte("GIF89a")) || !bytes.HasSuffix(data, []byte{0x3b}) {
		t.Errorf("the file was not replaced by a GIF: %d bytes", len(data))
	}
	if got := names(t, dir); !slices.Equal(got, []string{"demo.gif"}) {
		t.Errorf("files left: %v", got)
	}
}

// stopsAfter is a context that says it is done after n calls of Err.
type stopsAfter struct {
	context.Context
	n int
}

func (s *stopsAfter) Err() error {
	if s.n <= 0 {
		return context.Canceled
	}
	s.n--
	return nil
}

func TestCtrlCStopsAtOnceWithNoFile(t *testing.T) {
	src := historyFile(t, recordHistory(8, 80))
	dir := t.TempDir()
	out := filepath.Join(dir, "demo.gif")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for name, ctx := range map[string]context.Context{
		"before the history is read": cancelled,
		"while the history is read":  &stopsAfter{Context: context.Background(), n: 0},
		"at the first frame":         &stopsAfter{Context: context.Background(), n: 1},
		"while drawing":              &stopsAfter{Context: context.Background(), n: 6},
		"at the end":                 &stopsAfter{Context: context.Background(), n: 1 + 18},
	} {
		stdout, stderr, code := terminalCtx(t, ctx, "-o", out, "--duration", "2", "--fps", "4", src)
		if code != exitInterrupted {
			t.Errorf("%s: exit %d, want 130: %s", name, code, stderr)
		}
		if stdout != "" || !strings.Contains(stderr, "interrupted") {
			t.Errorf("%s: output %q, %q", name, stdout, stderr)
		}
		if data, _ := os.ReadFile(out); string(data) != "old" {
			t.Errorf("%s: the file was changed", name)
		}
		if got := names(t, dir); !slices.Equal(got, []string{"demo.gif"}) {
			t.Errorf("%s: files left: %v", name, got)
		}
	}
}

func TestLongAutoDurationIsCutForAGIF(t *testing.T) {
	// 300 commits over 200 weeks: auto gives more than 20 seconds.
	long := recordHistory(300, 24*7*2/3)
	auto := replay.AutoSeconds(long.Commits)
	if auto <= 20 {
		t.Fatalf("the test history gives %v s, it must give more than 20", auto)
	}
	src := historyFile(t, long)
	out := filepath.Join(t.TempDir(), "long.gif")
	_, stderr, code := terminal(t, "-o", out, "--fps", "2", src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "replay: 20 s (auto), pace by ") {
		t.Errorf("the line does not say the length used:\n%s", stderr)
	}
	if !strings.Contains(stderr, fmt.Sprintf("would give %g s", auto)) || !strings.Contains(stderr, "limited to 20 s") {
		t.Errorf("no line about the limit:\n%s", stderr)
	}
	// 20 seconds and a hold of 3 seconds, at 2 frames a second.
	g, _ := decodeFile(t, out)
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if total != 2300 {
		t.Errorf("the delays add up to %d, want 2300", total)
	}

	// A number of seconds is used as it is, even above 20.
	out = filepath.Join(t.TempDir(), "30.gif")
	_, stderr, code = terminal(t, "-o", out, "--fps", "1", "--duration", "30", src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.Contains(stderr, "limited") || !strings.Contains(stderr, "replay: 30 s, pace by") {
		t.Errorf("a duration given is changed:\n%s", stderr)
	}
	g, _ = decodeFile(t, out)
	total = 0
	for _, d := range g.Delay {
		total += d
	}
	if total != 3300 {
		t.Errorf("the delays add up to %d, want 3300 (30 s and a hold of 3)", total)
	}

	// A history whose auto length is short is left alone.
	short := historyFile(t, recordHistory(12, 80))
	_, stderr, code = terminal(t, "-o", filepath.Join(t.TempDir(), "s.gif"), "--fps", "1", short)
	if code != 0 || strings.Contains(stderr, "limited") || !strings.Contains(stderr, "(auto)") {
		t.Errorf("exit %d:\n%s", code, stderr)
	}
}

func TestResolveRecordPacing(t *testing.T) {
	long := recordHistory(300, 112)
	var buf bytes.Buffer
	// A GIF is cut before the frames are computed, so the frames are 20 s of them.
	r := resolveRecordPacing(replay.DefaultPacing, gifFormat, long, 10, &buf)
	if r.Seconds != 20 || r.Frames != 200 || !r.AutoDuration {
		t.Errorf("%+v", r)
	}
	// The pace is chosen for the length that is used.
	if want := replay.AutoPace(long.Commits, 20); !r.AutoPace || r.Pace != want {
		t.Errorf("pace %v, want %v chosen for 20 s", r.Pace, want)
	}
	buf.Reset()
	r = resolveRecordPacing(replay.Pacing{Pace: replay.PaceTime, Duration: 45}, gifFormat, long, 10, &buf)
	if r.Seconds != 45 || r.Frames != 450 || r.AutoDuration || r.Pace != replay.PaceTime {
		t.Errorf("%+v", r)
	}
	if buf.Len() != 0 {
		t.Errorf("a pacing given in full is reported: %q", buf.String())
	}
}

func TestParseRecordSize(t *testing.T) {
	good := map[string][2]int{
		"1080p": {1920, 1080}, "720p": {1280, 720}, "square": {1080, 1080}, "vertical": {1080, 1920},
		" Square ": {1080, 1080}, "1920x1080": {1920, 1080}, "800X448": {800, 448}, "0800x0448": {800, 448},
		"1x1": {1, 1}, "5000x5000": {5000, 5000},
	}
	for s, want := range good {
		w, h, err := parseRecordSize(s)
		if err != nil || w != want[0] || h != want[1] {
			t.Errorf("%q: %d, %d, %v; want %v", s, w, h, err, want)
		}
	}
	for _, s := range []string{"", "x", "800x", "x448", "800", "800x448x2", "-800x448", "800x-448", "8e2x448", "800,448", "800×448", "٨٠٠x448", "720", "0x", "1 080x720"} {
		if w, h, err := parseRecordSize(s); err == nil {
			t.Errorf("%q was read as %dx%d", s, w, h)
		}
	}
}

func FuzzParseRecordSize(f *testing.F) {
	for _, s := range []string{"1080p", "800x448", "", "x", "99999999999999999999x1", "-1x-1", "\x00x\x00", "٣x٣", "1X1", "square ", "800x448\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		w, h, err := parseRecordSize(s)
		if err != nil {
			if w != 0 || h != 0 {
				t.Fatalf("%q: an error with a size %dx%d", s, w, h)
			}
			return
		}
		if w < 0 || h < 0 {
			t.Fatalf("%q: %dx%d", s, w, h)
		}
		// Whatever is read, the layout either accepts it or says why not.
		l, err := raster.NewLayout(w, h)
		if err != nil {
			if err.Error() == "" {
				t.Fatalf("%q: an empty message", s)
			}
			return
		}
		if l.Cols < raster.MinCols || l.Rows < raster.MinRows || l.Width != w || l.Height != h || l.MarginX < 0 || l.MarginY < 0 {
			t.Fatalf("%q: %+v", s, l)
		}
		if l.Cols*l.CellW+2*l.MarginX > w || l.Rows*l.CellH+2*l.MarginY > h {
			t.Fatalf("%q: the grid does not fit in %dx%d: %+v", s, w, h, l)
		}
	})
}

func TestTempFile(t *testing.T) {
	dir := t.TempDir()
	final := filepath.Join(dir, "out.gif")
	if err := os.WriteFile(final, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp, err := createTemp(final)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(tmp.name) != dir {
		t.Errorf("the temporary file is in %s, not next to the file", filepath.Dir(tmp.name))
	}
	if _, err := tmp.f.WriteString("new"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(final); string(data) != "old" {
		t.Error("the file changed before the commit")
	}
	if err := tmp.commit(); err != nil {
		t.Fatal(err)
	}
	tmp.discard() // after a commit it does nothing
	if data, _ := os.ReadFile(final); string(data) != "new" {
		t.Errorf("the file holds %q", data)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"out.gif"}) {
		t.Errorf("files: %v", got)
	}

	tmp, err = createTemp(final)
	if err != nil {
		t.Fatal(err)
	}
	tmp.discard()
	tmp.discard()
	if got := names(t, dir); !slices.Equal(got, []string{"out.gif"}) {
		t.Errorf("files after discard: %v", got)
	}

	// Two at once do not meet.
	a, err := createTemp(final)
	if err != nil {
		t.Fatal(err)
	}
	b, err := createTemp(final)
	if err != nil {
		t.Fatal(err)
	}
	if a.name == b.name {
		t.Error("two temporary files have the same name")
	}
	a.discard()
	b.discard()
}

func TestOutputNamesThatAreHostile(t *testing.T) {
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	for _, name := range []string{"a b.gif", "漢字 ünï.gif", "-dash.gif", "it's [x] {y} $z `w` ;&.gif", ".hidden.gif", "x.gif.gif"} {
		out := filepath.Join(dir, name)
		if _, stderr, code := terminal(t, "-o", out, "--duration", "1", "--fps", "2", src); code != 0 {
			t.Errorf("%q: exit %d: %s", name, code, stderr)
			continue
		}
		if _, err := os.Stat(out); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	if got := len(names(t, dir)); got != 6 {
		t.Errorf("%d files, want 6: %v", got, names(t, dir))
	}
}

func TestProgress(t *testing.T) {
	var off bytes.Buffer
	p := &progress{w: &off}
	p.message("reading")
	p.update(5, 10)
	p.clear()
	if off.Len() != 0 {
		t.Errorf("progress wrote %q when it is off", off.String())
	}

	var on bytes.Buffer
	p = &progress{w: &on, on: true}
	p.update(0, 200)
	p.update(1, 200) // still 0%
	p.update(2, 200) // 1%
	p.update(2, 200)
	p.update(200, 200)
	p.update(1, 0) // nothing to divide
	want := "\rrecording: 0%\rrecording: 1%\rrecording: 100%"
	if on.String() != want {
		t.Errorf("progress wrote %q, want %q", on.String(), want)
	}
	on.Reset()
	p.clear()
	if !strings.HasPrefix(on.String(), "\r  ") || !strings.HasSuffix(on.String(), "\r") {
		t.Errorf("clear wrote %q", on.String())
	}
	on.Reset()
	p.clear() // nothing to erase
	if on.Len() != 0 {
		t.Errorf("a second clear wrote %q", on.String())
	}
}
