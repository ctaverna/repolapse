// Package testffmpeg is a stand-in for ffmpeg, for tests. It needs no other
// program and works on every system: a test binary calls Main first thing in
// its TestMain, and Install copies that binary under the name ffmpeg into a
// folder that goes first in PATH. When the copy is run, the variable named
// EnvMode is set, so Main plays the part of ffmpeg and exits.
package testffmpeg

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The variables that tell the stand-in what to do.
const (
	// EnvMode chooses how the stand-in behaves; see run.
	EnvMode = "REPOLAPSE_FAKE_FFMPEG"
	// EnvArgs is a file that gets the arguments of every run, one to a line,
	// each run ended by a line with ---.
	EnvArgs = "REPOLAPSE_FAKE_ARGS"
	// EnvPID is a file that gets the process number of the encoding run.
	EnvPID = "REPOLAPSE_FAKE_PID"
	// EnvRead is a file that is written when the encoding run has read every frame.
	EnvRead = "REPOLAPSE_FAKE_READ"
)

// The modes.
const (
	// OK reads the frames, writes "frames=N bytes=M" in the output file and
	// ends well.
	OK = "ok"
	// NoX264 has no libx264 in its list of encoders.
	NoX264 = "no-x264"
	// BrokenList fails when asked for its encoders.
	BrokenList = "broken-list"
	// FailEarly says something with control characters and ends with status 1
	// without reading a frame.
	FailEarly = "fail-early"
	// FailLate reads every frame, then fails.
	FailLate = "fail-late"
	// Noisy writes a megabyte on its standard error before it reads a frame,
	// then ends well.
	Noisy = "noisy"
	// NoisyFail is Noisy, ending with an error.
	NoisyFail = "noisy-fail"
	// Hang never reads and never ends, until it is killed.
	Hang = "hang"
	// SlowClose reads every frame, then does not end until it is killed.
	SlowClose = "slow-close"
)

// Main plays the part of ffmpeg when the variable of the mode is set, and then
// does not return. Otherwise it does nothing.
func Main() {
	if mode := os.Getenv(EnvMode); mode != "" {
		os.Exit(run(mode, os.Args[1:]))
	}
}

// Fake is an installed stand-in.
type Fake struct {
	// ArgsFile holds the arguments of the runs.
	ArgsFile string
	// PIDFile holds the process number of the encoding run.
	PIDFile string
	// ReadFile is written when the encoding run has read every frame.
	ReadFile string
}

// Install puts a stand-in that behaves as mode says first in PATH, for the
// test.
func Install(t testing.TB, mode string) *Fake {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &Fake{ArgsFile: filepath.Join(dir, "args.txt"), PIDFile: filepath.Join(dir, "pid.txt"), ReadFile: filepath.Join(dir, "read.txt")}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(EnvMode, mode)
	t.Setenv(EnvArgs, f.ArgsFile)
	t.Setenv(EnvPID, f.PIDFile)
	t.Setenv(EnvRead, f.ReadFile)
	return f
}

// NoFFmpeg makes PATH a folder with nothing in it, for the test.
func NoFFmpeg(t testing.TB) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	t.Setenv(EnvMode, "")
}

// Runs gives the arguments of every run of the stand-in, in order.
func (f *Fake) Runs(t testing.TB) [][]string {
	t.Helper()
	data, err := os.ReadFile(f.ArgsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var runs [][]string
	var cur []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		switch line {
		case "":
		case "---":
			runs = append(runs, cur)
			cur = nil
		default:
			cur = append(cur, line)
		}
	}
	return runs
}

// Started waits until the encoding run has said its process number, and gives it. It fails the test after a minute.
func (f *Fake) Started(t testing.TB) int {
	t.Helper()
	return waitFor(t, "the encoding run to start", func() int { return f.PID(t) })
}

// HasRead waits until the encoding run has read every frame. It fails the test after a minute.
func (f *Fake) HasRead(t testing.TB) {
	t.Helper()
	waitFor(t, "the encoding run to read every frame", func() int {
		if _, err := os.Stat(f.ReadFile); err != nil {
			return 0
		}
		return 1
	})
}

func waitFor(t testing.TB, what string, value func() int) int {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if n := value(); n > 0 {
			return n
		}
	}
	t.Errorf("timed out waiting for %s", what)
	return 0
}

// PID is the process number of the encoding run, or 0 if there was none.
func (f *Fake) PID(t testing.TB) int {
	t.Helper()
	data, err := os.ReadFile(f.PIDFile)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}

func run(mode string, args []string) int {
	if path := os.Getenv(EnvArgs); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(args, "\n")+"\n---")
			_ = f.Close()
		}
	}
	for _, a := range args {
		if a == "-encoders" {
			return listEncoders(mode)
		}
	}
	if path := os.Getenv(EnvPID); path != "" {
		_ = os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644)
	}
	out := strings.TrimPrefix(args[len(args)-1], "file:")

	switch mode {
	case FailEarly:
		fmt.Fprint(os.Stderr, "\x1b[31mboom\x1b[0m: bad \x07thing\r\nsecond line \u202e here\n")
		return 1
	case Hang:
		// Not select {}: with nothing else running, Go ends that as a deadlock on
		// some systems. The limit keeps a run that nobody killed from staying.
		time.Sleep(time.Minute)
		return 1
	case Noisy, NoisyFail:
		chunk := strings.Repeat("noise noise noise noise noise noise noise noise noise noise\n", 16)
		for i := 0; i < 1100; i++ {
			fmt.Fprint(os.Stderr, chunk)
		}
	}
	n, err := io.Copy(io.Discard, os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "reading:", err)
		return 1
	}
	if path := os.Getenv(EnvRead); path != "" {
		_ = os.WriteFile(path, []byte(strconv.FormatInt(n, 10)), 0o644)
	}
	switch mode {
	case SlowClose:
		time.Sleep(time.Minute)
		return 1
	case FailLate:
		fmt.Fprintln(os.Stderr, "Conversion failed!")
		return 1
	case NoisyFail:
		fmt.Fprintln(os.Stderr, "last words")
		return 1
	}
	size := 0
	for i, a := range args {
		if a == "-s" && i+1 < len(args) {
			var w, h int
			if _, err := fmt.Sscanf(args[i+1], "%dx%d", &w, &h); err == nil {
				size = w * h * 4
			}
		}
	}
	frames := int64(0)
	if size > 0 {
		frames = n / int64(size)
	}
	if err := os.WriteFile(out, []byte(fmt.Sprintf("frames=%d bytes=%d\n", frames, n)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func listEncoders(mode string) int {
	switch mode {
	case BrokenList:
		fmt.Fprintln(os.Stderr, "ffmpeg: cannot list the encoders")
		return 3
	case NoX264:
		fmt.Println("Encoders:\n V....D libx264rgb           libx264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 RGB (codec h264)\n V....D mpeg4                MPEG-4 part 2")
		return 0
	}
	fmt.Println("Encoders:\n V..... = Video\n ------\n V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 (codec h264)\n V....D libx264rgb           libx264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 RGB (codec h264)")
	return 0
}
