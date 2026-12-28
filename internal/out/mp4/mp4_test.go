package mp4

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/testffmpeg"
)

func TestMain(m *testing.M) {
	testffmpeg.Main()
	os.Exit(m.Run())
}

func TestFind(t *testing.T) {
	testffmpeg.NoFFmpeg(t)
	if _, err := Find(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Errorf("with no ffmpeg: %v", err)
	}

	f := testffmpeg.Install(t, testffmpeg.NoX264)
	if _, err := Find(context.Background()); !errors.Is(err, ErrNoEncoder) {
		t.Errorf("without libx264: %v", err)
	}
	if runs := f.Runs(t); len(runs) != 1 || !slices.Equal(runs[0], []string{"-hide_banner", "-encoders"}) {
		t.Errorf("runs: %q", runs)
	}

	testffmpeg.Install(t, testffmpeg.BrokenList)
	_, err := Find(context.Background())
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoEncoder) || !strings.Contains(err.Error(), "cannot list the encoders") {
		t.Errorf("an ffmpeg that fails: %v", err)
	}

	testffmpeg.Install(t, testffmpeg.OK)
	path, err := Find(context.Background())
	if err != nil || path == "" {
		t.Errorf("a good ffmpeg: %q, %v", path, err)
	}
}

func TestFindDoesNotTakeAProgramFromTheCurrentFolder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	testffmpeg.NoFFmpeg(t)
	name := "ffmpeg"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Find(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Errorf("a program in the current folder was taken: %v", err)
	}
}

func TestArgs(t *testing.T) {
	a := Args(Options{Width: 1920, Height: 1080, FPS: 24, Output: "-odd:name %05d 'q' \"r\".tmp"})
	want := "-hide_banner -loglevel error -y -f rawvideo -pix_fmt rgba -s 1920x1080 -r 24 -i - " +
		"-vf scale=out_color_matrix=bt709:out_range=tv,setparams=colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=tv -c:v libx264 -crf 20 -pix_fmt yuv420p " +
		"-colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv -movflags +faststart -f mp4"
	if got := strings.Join(a[:len(a)-1], " "); got != want {
		t.Errorf("arguments:\n%s\nwant:\n%s", got, want)
	}
	if last := a[len(a)-1]; last != "file:-odd:name %05d 'q' \"r\".tmp" {
		t.Errorf("the output is %q: it must be one argument that starts with file:", last)
	}
	// A quality that is given replaces 20, and nothing else changes.
	b := Args(Options{Width: 1920, Height: 1080, FPS: 24, CRF: 23, Output: "x"})
	if got, want := strings.Join(b[:len(b)-1], " "), strings.Replace(want, "-crf 20", "-crf 23", 1); got != want {
		t.Errorf("arguments with CRF 23:\n%s\nwant:\n%s", got, want)
	}
}

func frame(o Options) []byte { return make([]byte, o.Width*o.Height*4) }

func TestEncodeGivesFFmpegEveryFrame(t *testing.T) {
	f := testffmpeg.Install(t, testffmpeg.OK)
	out := filepath.Join(t.TempDir(), "out.tmp")
	o := Options{Width: 64, Height: 48, FPS: 12, Output: out}
	e, err := Start(context.Background(), mustFind(t), o)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		if err := e.WriteFrame(frame(o)); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.WriteFrame(make([]byte, 10)); err == nil {
		t.Error("a frame of the wrong size was accepted")
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(out); string(data) != "frames=7 bytes=86016\n" {
		t.Errorf("ffmpeg got %q", data)
	}
	runs := f.Runs(t) // the first is Find asking for the encoders
	if len(runs) != 2 || !slices.Equal(runs[1], Args(o)) {
		t.Errorf("run: %q", runs)
	}
	e.Abort() // after Close it does nothing
}

func mustFind(t *testing.T) string {
	t.Helper()
	p, err := Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWhenFFmpegDiesEarlyTheErrorIsWhatItSaid(t *testing.T) {
	testffmpeg.Install(t, testffmpeg.FailEarly)
	o := Options{Width: 320, Height: 200, FPS: 12, Output: filepath.Join(t.TempDir(), "o.tmp")}
	e, err := Start(context.Background(), mustFind(t), o)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 500; i++ {
			if err := e.WriteFrame(frame(o)); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("writing to a dead ffmpeg hangs")
	}
	var fe *Error
	if !errors.As(err, &fe) {
		t.Fatalf("error %v is not an *Error", err)
	}
	msg := err.Error()
	for _, want := range []string{"boom: bad thing", "second line", "exit status 1"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the error does not say %q:\n%s", want, msg)
		}
	}
	for _, bad := range []string{"\x1b", "\x07", "\u202e", "broken pipe", "closed"} {
		if strings.Contains(msg, bad) {
			t.Errorf("the error holds %q:\n%q", bad, msg)
		}
	}
	if err := e.Close(); err == nil {
		t.Error("Close gave no error for a failed run")
	}
}

func TestAnErrorAfterTheLastFrame(t *testing.T) {
	testffmpeg.Install(t, testffmpeg.FailLate)
	o := Options{Width: 32, Height: 32, FPS: 12, Output: filepath.Join(t.TempDir(), "o.tmp")}
	e, err := Start(context.Background(), mustFind(t), o)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := e.WriteFrame(frame(o)); err != nil {
			t.Fatal(err)
		}
	}
	err = e.Close()
	if err == nil || !strings.Contains(err.Error(), "Conversion failed!") {
		t.Errorf("error %v", err)
	}
}

func TestWhatFFmpegSaysIsReadWhileFramesGoIn(t *testing.T) {
	for _, mode := range []string{testffmpeg.Noisy, testffmpeg.NoisyFail} {
		testffmpeg.Install(t, mode)
		o := Options{Width: 320, Height: 200, FPS: 12, Output: filepath.Join(t.TempDir(), "o.tmp")}
		e, err := Start(context.Background(), mustFind(t), o)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			for i := 0; i < 20; i++ {
				if err := e.WriteFrame(frame(o)); err != nil {
					done <- err
					return
				}
			}
			done <- e.Close()
		}()
		var err2 error
		select {
		case err2 = <-done:
		case <-time.After(60 * time.Second):
			t.Fatalf("%s: a deadlock between the frames and the messages", mode)
		}
		if mode == testffmpeg.Noisy && err2 != nil {
			t.Errorf("%s: %v", mode, err2)
		}
		if mode == testffmpeg.NoisyFail {
			if err2 == nil || !strings.HasSuffix(err2.Error(), "last words") {
				t.Errorf("%s: %v", mode, err2)
			}
			if n := strings.Count(err2.Error(), "\n"); n > tailLines {
				t.Errorf("%s: %d lines in the error", mode, n)
			}
		}
	}
}

func TestCancellingKillsFFmpegAndEndsTheWrite(t *testing.T) {
	f := testffmpeg.Install(t, testffmpeg.Hang)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	o := Options{Width: 640, Height: 384, FPS: 12, Output: filepath.Join(t.TempDir(), "o.tmp")}
	e, err := Start(ctx, mustFind(t), o)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		for { // the pipe fills, since ffmpeg reads nothing, and the write blocks
			if err := e.WriteFrame(frame(o)); err != nil {
				done <- err
				return
			}
		}
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("no error")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the write does not end when ffmpeg is killed")
	}
	e.Abort()
	checkGone(t, f.PID(t))
}

func TestAbortKillsAHangingFFmpeg(t *testing.T) {
	f := testffmpeg.Install(t, testffmpeg.Hang)
	o := Options{Width: 64, Height: 48, FPS: 12, Output: filepath.Join(t.TempDir(), "o.tmp")}
	e, err := Start(context.Background(), mustFind(t), o)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	finished := make(chan struct{})
	go func() { e.Abort(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(30 * time.Second):
		t.Fatal("Abort does not end")
	}
	checkGone(t, f.PID(t))
}

func TestLastLines(t *testing.T) {
	in := "cut off\nfirst\x1b[31m red\x1b[0m\rsecond\x07\n\n  third \u202e\ttab\nbad \xff byte\n"
	got := LastLines([]byte(in), true, 10)
	for _, line := range strings.Split(got, "\n") {
		if strings.ContainsAny(line, "\x1b\x07\u202e\r\t") {
			t.Errorf("a control character in %q", line)
		}
	}
	if strings.Contains(got, "cut off") {
		t.Error("the first line of a cut text was kept")
	}
	if !strings.Contains(got, "first red") || !strings.Contains(got, "second") || !strings.Contains(got, "third  tab") || !strings.Contains(got, "bad \ufffd byte") {
		t.Errorf("lines: %q", got)
	}
	if got := LastLines([]byte(in), false, 10); !strings.Contains(got, "cut off") {
		t.Error("the first line of a whole text was dropped")
	}
	if got := LastLines([]byte("a\nb\nc\nd\n"), false, 2); got != "  c\n  d" {
		t.Errorf("last 2: %q", got)
	}
	if LastLines(nil, false, 3) != "" || LastLines([]byte("\x1b\x07\n\n"), false, 3) != "" {
		t.Error("nothing to say gave text")
	}
}

func TestTailKeepsTheEnd(t *testing.T) {
	tl := &tail{max: 10}
	for _, s := range []string{"abcdef\n", "ghij\n", "klm\n"} {
		_, _ = tl.Write([]byte(s))
	}
	if len(tl.buf) != 10 || !bytes.HasSuffix(tl.buf, []byte("klm\n")) || !tl.truncated {
		t.Errorf("tail %q truncated %v", tl.buf, tl.truncated)
	}
}

// TestRealFFmpeg makes a few frames with the real program, when it is there.
func TestRealFFmpeg(t *testing.T) {
	path, err := Find(context.Background())
	if err != nil {
		t.Skipf("no usable ffmpeg: %v", err)
	}
	out := filepath.Join(t.TempDir(), "-odd: name %d 'q'.tmp")
	o := Options{Width: 64, Height: 48, FPS: 10, Output: out}
	e, err := Start(context.Background(), path, o)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		f := frame(o)
		for p := 0; p < len(f); p += 4 {
			f[p], f[p+1], f[p+2], f[p+3] = byte(i*20), 100, 200, 255
		}
		if err := e.WriteFrame(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data[:32], []byte("ftyp")) {
		t.Errorf("not an MP4: %q", data[:32])
	}
	// The index is at the start: moov comes before mdat.
	if moov, mdat := bytes.Index(data, []byte("moov")), bytes.Index(data, []byte("mdat")); moov < 0 || mdat < 0 || moov > mdat {
		t.Errorf("moov at %d, mdat at %d", moov, mdat)
	}
}
