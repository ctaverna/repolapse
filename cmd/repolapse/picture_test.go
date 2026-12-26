package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/replay"
)

// The history of these tests has 12 commits, one every 80 hours from 2020-01-06
// to 2020-02-12. The replay shows two of them in its first frame and one in
// each of the next: 13 January is in frame 2, and nobody committed on the 11th.
const pictureHistoryArgs = "--duration 3 --fps 4 --pace commits --size 640x384"

func pictureArgs(out string, extra ...string) []string {
	return append(append([]string{"-o", out}, strings.Fields(pictureHistoryArgs)...), extra...)
}

func decodePNG(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("the standard library cannot decode %s: %v", path, err)
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

// replayPicture draws a step of the replay the program draws, without the
// program: step 0 is the last one, and a date is looked up with StepAt.
func replayPicture(t *testing.T, src, style, date string, summary bool) *image.RGBA {
	t.Helper()
	h, meta, err := decodeHistory(src)
	if err != nil {
		t.Fatal(err)
	}
	look, err := replay.ParseLook(style, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if summary {
		look = look.WithSummary()
	}
	layout, err := raster.NewLayout(640, 384)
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
	step := rp.Steps()
	if date != "" {
		var ok bool
		if step, ok = rp.StepAt(date); !ok {
			t.Fatalf("no step at %s", date)
		}
	}
	if _, err := painter.Paint(rp.Grid(step)); err != nil {
		t.Fatal(err)
	}
	return painter.Image()
}

func TestPictureIsTheFinalPictureOfTheReplayWithTheSummary(t *testing.T) {
	src := historyFile(t, recordHistory(12, 80))
	for _, style := range []string{"skyline", "treemap", "petri"} {
		out := filepath.Join(t.TempDir(), "end.png")
		stdout, stderr, code := terminal(t, append(pictureArgs(out, "--style", style), src)...)
		if code != 0 || stdout != "" {
			t.Fatalf("%s: exit %d, stdout %q: %s", style, code, stdout, stderr)
		}
		if !strings.Contains(stderr, "wrote "+out+", 640x384 pixels, ") || strings.Contains(stderr, " s,") {
			t.Errorf("%s: no line about the picture:\n%s", style, stderr)
		}
		if info, err := os.Stat(out); err != nil || !strings.HasSuffix(strings.TrimSpace(stderr), ", "+humanSize(info.Size())) {
			t.Errorf("%s: the weight is not the size of the file (%v):\n%s", style, err, stderr)
		}
		got := decodePNG(t, out)
		if want := replayPicture(t, src, style, "", true); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%s: the picture is not the last step of the replay with the summary", style)
		}
		if bare := replayPicture(t, src, style, "", false); bytes.Equal(got.Pix, bare.Pix) {
			t.Errorf("%s: the summary is not on the picture", style)
		}
		for i := 3; i < len(got.Pix); i += 4 {
			if got.Pix[i] != 0xff {
				t.Fatalf("%s: a pixel is not opaque", style)
			}
		}
	}
}

func TestPictureWithAHUDGivenHasNoSummary(t *testing.T) {
	src := historyFile(t, recordHistory(12, 80))
	out := filepath.Join(t.TempDir(), "end.png")
	if _, stderr, code := terminal(t, append(pictureArgs(out, "--hud", "none"), src)...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := decodePNG(t, out)
	if with := replayPicture(t, src, "", "", true); bytes.Equal(got.Pix, with.Pix) {
		t.Error("--hud none has the summary on the picture")
	}
}

func TestPictureAtADate(t *testing.T) {
	src := historyFile(t, recordHistory(12, 80))
	picture := func(date string) *image.RGBA {
		out := filepath.Join(t.TempDir(), "at.png")
		if _, stderr, code := terminal(t, append(pictureArgs(out, "--at", date), src)...); code != 0 {
			t.Fatalf("--at %s: exit %d: %s", date, code, stderr)
		}
		return decodePNG(t, out)
	}
	onTheDay := picture("2020-01-13")
	if want := replayPicture(t, src, "", "2020-01-13", false); !bytes.Equal(onTheDay.Pix, want.Pix) {
		t.Error("a day with a commit: the picture is not the frame of the replay")
	}
	// A day with no commit gives the first frame of the next commit.
	if quiet := picture("2020-01-11"); !bytes.Equal(quiet.Pix, onTheDay.Pix) {
		t.Error("a day with no commit is not the frame of the next one")
	}
	// Before the first commit: the first frame that has one.
	before := picture("2019-06-01")
	if want := replayPicture(t, src, "", "2019-06-01", false); !bytes.Equal(before.Pix, want.Pix) {
		t.Error("before the first commit: the picture is not the first frame with a commit")
	}
	if bytes.Equal(before.Pix, onTheDay.Pix) {
		t.Error("before the first commit gives the picture of a later day")
	}
	// The last day.
	last := picture("2020-02-12")
	if want := replayPicture(t, src, "", "2020-02-12", false); !bytes.Equal(last.Pix, want.Pix) {
		t.Error("the last day: the picture is not the frame of the replay")
	}
	// A picture at a date has no summary.
	if bytes.Equal(last.Pix, replayPicture(t, src, "", "", true).Pix) {
		t.Error("a picture at a date has the summary")
	}

	out := filepath.Join(t.TempDir(), "late.png")
	_, stderr, code := terminal(t, append(pictureArgs(out, "--at", "2020-02-13"), src)...)
	if code != 1 || !strings.Contains(stderr, "the replay ends on 2020-02-12") {
		t.Errorf("after the last commit: exit %d: %s", code, stderr)
	}
	if got := names(t, filepath.Dir(out)); len(got) != 0 {
		t.Errorf("files left: %v", got)
	}
	for _, bad := range []string{"yesterday", "2020-13-01", "2020-1-5", "2020-01-13T10:00:00", ""} {
		_, stderr, code := terminal(t, append(pictureArgs(out, "--at", bad), src)...)
		if code != 2 || !strings.Contains(stderr, "--at must be a date") {
			t.Errorf("--at %q: exit %d: %s", bad, code, stderr)
		}
	}
}

func TestPictureGivesTheSameBytesTwice(t *testing.T) {
	src := historyFile(t, recordHistory(12, 80))
	dir := t.TempDir()
	var files [][]byte
	for _, name := range []string{"a.png", "b.PNG"} {
		if _, stderr, code := terminal(t, append(pictureArgs(filepath.Join(dir, name), "--style", "petri"), src)...); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, data)
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("the same input gave different files")
	}
}

func TestPictureDefaultsAre1080pAndTheRatesOfAnMP4(t *testing.T) {
	src := historyFile(t, recordHistory(12, 80))
	out := filepath.Join(t.TempDir(), "d.png")
	_, stderr, code := terminal(t, "-o", out, "--duration", "2", src)
	if code != 0 || !strings.Contains(stderr, "1920x1080 pixels") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	// An odd size is allowed for a picture, and 60 frames a second.
	if _, stderr, code = terminal(t, "-o", out, "--duration", "1", "--fps", "60", "--size", "641x385", src); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if got := decodePNG(t, out); got.Rect.Dx() != 641 || got.Rect.Dy() != 385 {
		t.Errorf("the picture is %v", got.Rect)
	}
	if _, stderr, code = terminal(t, "-o", out, "--fps", "61", src); code != 2 || !strings.Contains(stderr, "--fps must be from 1 to 60 for a PNG") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestPictureKeepsTheRulesOfAFile(t *testing.T) {
	src := historyFile(t, recordHistory(8, 80))
	dir := t.TempDir()

	// A place that cannot be written is known before the history is read.
	missing := filepath.Join(dir, "no-such-folder", "a.png")
	_, stderr, code := terminal(t, "-o", missing, filepath.Join(dir, "no-such-history"))
	if code != 1 || !strings.Contains(stderr, "does not exist") || strings.Contains(stderr, "no-such-history") {
		t.Errorf("missing folder: exit %d: %s", code, stderr)
	}

	// A file is replaced when the picture is made, kept after an error.
	out := filepath.Join(dir, "demo.png")
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code = terminal(t, "-o", out, "--highlight", "Nobody", src); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if data, _ := os.ReadFile(out); string(data) != "old" {
		t.Errorf("the file was changed: %q", data)
	}
	if _, stderr, code = terminal(t, append(pictureArgs(out), src)...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if data, _ := os.ReadFile(out); !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Errorf("the file was not replaced by a picture")
	}
	if got := names(t, dir); !slices.Equal(got, []string{"demo.png"}) {
		t.Errorf("files left: %v", got)
	}

	// Ctrl+C leaves the file as it was and no temporary file.
	if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, 2} {
		ctx := &stopsAfter{Context: context.Background(), n: n}
		stdout, stderr, code := terminalCtx(t, ctx, append(pictureArgs(out), src)...)
		if code != exitInterrupted || stdout != "" || !strings.Contains(stderr, "interrupted") {
			t.Errorf("after %d checks: exit %d, %q, %q", n, code, stdout, stderr)
		}
		if data, _ := os.ReadFile(out); string(data) != "old" {
			t.Errorf("after %d checks: the file was changed", n)
		}
		if got := names(t, dir); !slices.Equal(got, []string{"demo.png"}) {
			t.Errorf("after %d checks: files left: %v", n, got)
		}
	}
}

// failingWriter fails after n bytes.
type failingWriter struct{ n int }

func (f *failingWriter) Write(p []byte) (int, error) {
	if f.n < len(p) {
		return 0, errors.New("disk full")
	}
	f.n -= len(p)
	return len(p), nil
}

func TestPictureThatCannotBeWrittenIsAnError(t *testing.T) {
	sink := &pngSink{w: &failingWriter{n: 10}}
	if err := sink.Add(image.NewRGBA(image.Rect(0, 0, 64, 64)), image.Rect(0, 0, 64, 64)); err != nil {
		t.Fatal(err)
	}
	if err := sink.Close(); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("Close = %v", err)
	}
}
