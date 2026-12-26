// Package mp4 writes an MP4 video by running ffmpeg, which it does not
// include: the frames go to its standard input as raw pixels. The program is
// the one found in PATH; nothing is downloaded and no shell is used.
package mp4

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

var (
	// ErrNotFound is the error when there is no ffmpeg in PATH.
	ErrNotFound = errors.New("ffmpeg was not found in the PATH")
	// ErrNoEncoder is the error when ffmpeg has no libx264 encoder.
	ErrNoEncoder = errors.New("this ffmpeg has no libx264 encoder")
)

const (
	// listTimeout is how long ffmpeg has to list its encoders.
	listTimeout = 20 * time.Second
	// exitWait is how long a run that stopped reading its input has to end.
	exitWait = 5 * time.Second
	// tailSize is how much of what ffmpeg says is kept.
	tailSize = 4 << 10
	// tailLines is how many lines of it an error shows.
	tailLines = 10
)

// Find looks for ffmpeg in PATH and checks that it has the libx264 encoder. It
// returns ErrNotFound or ErrNoEncoder, or another error when ffmpeg is there
// but cannot be run.
func Find(ctx context.Context) (string, error) {
	// LookPath does not take a program from the current folder.
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-hide_banner", "-encoders")
	prepare(cmd)
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout = &limitWriter{w: &out, max: 4 << 20}
	errs := &tail{max: tailSize}
	cmd.Stderr = errs
	if err := cmd.Run(); err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return "", cerr
		}
		msg := fmt.Sprintf("ffmpeg could not list its encoders: %v", err)
		if l := errs.lines(); l != "" {
			msg += ":\n" + l
		}
		return "", errors.New(msg)
	}
	for _, line := range strings.Split(out.String(), "\n") {
		// The flags come first, then the name: " V....D libx264   libx264 H.264 …".
		if f := strings.Fields(line); len(f) >= 2 && f[1] == "libx264" {
			return path, nil
		}
	}
	return "", ErrNoEncoder
}

// Options say what video to make.
type Options struct {
	Width, Height int
	FPS           int
	// Output is the file to write. It is given as file:NAME, so that a name
	// that starts with a dash or has a colon in it is not taken for an option
	// or a protocol, and the format is given, so that its extension does not
	// matter.
	Output string
}

// filter converts the picture to BT.709 limited range and tags the frames:
// recent versions of ffmpeg take the primaries and the transfer from the
// frames, not from the encoder options, and write "unknown" without setparams.
const filter = "scale=out_color_matrix=bt709:out_range=tv," +
	"setparams=colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=tv"

// Args are the arguments of ffmpeg: raw RGBA frames in, H.264 in 4:2:0 out at
// a constant rate, converted and tagged as BT.709 limited range, with the
// index at the start of the file.
func Args(o Options) []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", o.Width, o.Height),
		"-r", strconv.Itoa(o.FPS), "-i", "-",
		"-vf", filter,
		"-c:v", "libx264", "-crf", "20", "-pix_fmt", "yuv420p",
		"-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-color_range", "tv",
		"-movflags", "+faststart", "-f", "mp4", "file:" + o.Output,
	}
}

// Encoder is a running ffmpeg that is given frames.
type Encoder struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	errs   *tail
	done   chan struct{}
	waited error
	frame  int
	size   int
}

// Start runs ffmpeg (the path Find gave) to write a video. Cancelling ctx kills
// it. The output file is written by ffmpeg, by its name: the caller must not
// hold it open.
func Start(ctx context.Context, ffmpeg string, o Options) (*Encoder, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, Args(o)...)
	prepare(cmd)
	cmd.WaitDelay = 3 * time.Second
	e := &Encoder{cmd: cmd, errs: &tail{max: tailSize}, done: make(chan struct{}), size: o.Width * o.Height * 4}
	// What ffmpeg says is read as it comes, so that it never waits for us.
	cmd.Stderr = e.errs
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	e.stdin = stdin
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ffmpeg could not be run: %w", err)
	}
	go func() {
		e.waited = cmd.Wait()
		close(e.done)
	}()
	return e, nil
}

// WriteFrame gives ffmpeg one frame of RGBA pixels. When ffmpeg has stopped,
// the error is what it said, not the broken pipe.
func (e *Encoder) WriteFrame(pix []byte) error {
	if len(pix) != e.size {
		return fmt.Errorf("a frame of %d bytes, ffmpeg expects %d", len(pix), e.size)
	}
	if _, err := e.stdin.Write(pix); err != nil {
		return e.failure(err)
	}
	e.frame++
	return nil
}

// failure waits for ffmpeg, which has stopped reading, and says why it did.
func (e *Encoder) failure(cause error) error {
	_ = e.stdin.Close()
	select {
	case <-e.done:
	case <-time.After(exitWait):
		_ = kill(e.cmd)
		<-e.done
	}
	if e.waited != nil {
		return e.exitError(e.waited)
	}
	// ffmpeg ended well without the whole video: what it said, or the cause.
	return &Error{Output: e.errs.lines(), cause: cause, Status: "it stopped reading"}
}

// Close ends the video: it tells ffmpeg there are no more frames, waits for it
// to finish the file and reports how it ended. When it returns, ffmpeg is gone
// and no longer holds the file.
func (e *Encoder) Close() error {
	_ = e.stdin.Close()
	<-e.done
	if e.waited != nil {
		return e.exitError(e.waited)
	}
	return nil
}

// Abort kills ffmpeg and waits for it. It is safe after Close.
func (e *Encoder) Abort() {
	select {
	case <-e.done:
		return // gone: its process number may be someone else's by now
	default:
	}
	_ = kill(e.cmd)
	_ = e.stdin.Close()
	<-e.done
}

func (e *Encoder) exitError(err error) error {
	status := err.Error()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		status = ee.String()
	}
	return &Error{Status: status, Output: e.errs.lines(), cause: err}
}

// Error is a failure of ffmpeg, with the last lines of what it said.
type Error struct {
	Status string
	// Output is the last lines that ffmpeg wrote on its standard error, with
	// the control characters taken out.
	Output string
	cause  error
}

func (e *Error) Error() string {
	s := "ffmpeg failed (" + e.Status + ")"
	if e.Output != "" {
		s += ":\n" + e.Output
	}
	return s
}

func (e *Error) Unwrap() error { return e.cause }

// tail keeps the last bytes that were written to it.
type tail struct {
	mu        sync.Mutex
	buf       []byte
	max       int
	truncated bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append(t.buf[:0], t.buf[len(t.buf)-t.max:]...)
		t.truncated = true
	}
	return len(p), nil
}

// lines is the last lines of what was written, cleaned for a terminal and
// indented, or "" when nothing was.
func (t *tail) lines() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return LastLines(t.buf, t.truncated, tailLines)
}

// escapes matches the escape sequences of a terminal: colours and cursor
// moves (CSI), and titles and links (OSC).
var escapes = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)?`)

// LastLines turns what ffmpeg wrote into the last n lines of text that is safe
// to show: invalid UTF-8 and control characters, such as an escape sequence or
// a bell, and the characters that change the direction of the text, are taken
// out, and a carriage return ends a line. With cut, the first line may be only
// the end of a line, and is left out.
func LastLines(b []byte, cut bool, n int) string {
	s := strings.ToValidUTF8(string(b), "\ufffd")
	s = escapes.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r':
			return '\n'
		case r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	lines := strings.Split(s, "\n")
	if cut && len(lines) > 1 {
		lines = lines[1:]
	}
	var out []string
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, "  "+l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return strings.Join(out, "\n")
}

// limitWriter stops keeping what is written after max bytes, and goes on
// accepting it.
type limitWriter struct {
	w   *bytes.Buffer
	max int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if room := l.max - l.w.Len(); room > 0 {
		l.w.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
