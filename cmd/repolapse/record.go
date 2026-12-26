package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/out/gif"
	"github.com/ctaverna/repolapse/internal/out/mp4"
	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/source"
)

// A file of recordFormat is what the extension of the output chooses.
type recordFormat struct {
	name        string
	defaultSize string
	defaultFPS  int
	maxFPS      int
	// autoSeconds is the longest replay that --duration auto gives; 0 is no limit.
	autoSeconds float64
	// video is a format that needs ffmpeg, and whose sides must be even.
	video bool
}

// gifFormat is the animated image. A GIF grows by 0.2 to 0.3 MB a second, so
// --duration auto stops at 20 seconds.
var gifFormat = recordFormat{name: "GIF", defaultSize: "800x448", defaultFPS: 12, maxFPS: 50, autoSeconds: 20}

// mp4Format is the video, which ffmpeg writes. A video can be long: --duration
// auto is not cut.
var mp4Format = recordFormat{name: "MP4", defaultSize: "1080p", defaultFPS: 24, maxFPS: 60, video: true}

// maxRecordFrames is the most frames a file may have (a day at 12 frames a
// second is 1,036,800). It keeps a number of seconds that cannot be a replay
// from filling the disk or overflowing a count.
const maxRecordFrames = 1 << 20

// namedSizes are the sizes --size takes by name.
var namedSizes = []struct {
	name string
	w, h int
}{
	{"1080p", 1920, 1080},
	{"720p", 1280, 720},
	{"square", 1080, 1080},
	{"vertical", 1080, 1920},
}

// recordFormatOf chooses the format from the extension of the file, in any
// case.
func recordFormatOf(path string) (recordFormat, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".gif":
		return gifFormat, nil
	case ".mp4":
		return mp4Format, nil
	default:
		return recordFormat{}, fmt.Errorf("the file must end in .gif or .mp4, not %q", ext)
	}
}

// parseRecordSize reads --size: WxH in pixels, or one of the names. The
// limits of the size are checked by the layout.
func parseRecordSize(s string) (w, h int, err error) {
	t := strings.ToLower(strings.TrimSpace(s))
	for _, n := range namedSizes {
		if t == n.name {
			return n.w, n.h, nil
		}
	}
	bad := fmt.Errorf("--size must look like 1920x1080, or be one of %s, not %q", sizeNames(), truncateText(s, 40))
	a, b, ok := strings.Cut(t, "x")
	if !ok {
		return 0, 0, bad
	}
	if w, ok = sizeSide(a); !ok {
		return 0, 0, bad
	}
	if h, ok = sizeSide(b); !ok {
		return 0, 0, bad
	}
	return w, h, nil
}

// sizeSide reads digits. A number too long to be a size is given as one that
// is too large, which the layout refuses with the limit.
func sizeSide(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	if len(s) > 9 {
		return raster.MaxSide + 1, true
	}
	v, err := strconv.Atoi(s)
	return v, err == nil
}

func sizeNames() string {
	names := make([]string, len(namedSizes))
	for i, n := range namedSizes {
		names[i] = n.name
	}
	return strings.Join(names, ", ")
}

// truncateText shortens a text of the user for a message.
func truncateText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// runRecord writes the replay to a file. Ctrl+C stops it.
func runRecord(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return recordWith(ctx, args, stdout, stderr)
}

// recordWith is runRecord with the context that says when to stop.
func recordWith(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("repolapse record", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since, until := dateFlags(fs, "replay")
	compileFilter := filterFlags(fs)
	paceOpts := paceFlags(fs)
	outPath := fs.String("o", "", "write to this `file`; its extension chooses the format: .gif, or .mp4 (needs ffmpeg with libx264 in the PATH)")
	size := fs.String("size", "", "size of the picture in pixels: `WxH`, or "+sizeNames()+"\n"+
		"(from 640x384 to 3840 on a side, even for an MP4; default 1080p for an MP4, 800x448 for a GIF)")
	fontPath := fs.String("font", "", "a TrueType or OpenType font `file` (.ttf, .otf, .ttc) for the characters the built-in font does not have,\n"+
		"such as Chinese, Japanese and Korean; the first font of a collection is used. Fonts of the system are not looked for")
	fps := fs.Int("fps", 0, "frames per second: 1 to 60 for an MP4 (default 24), 1 to 50 for a GIF (default 12)")
	styleFlag, sceneryFlag, hudFlag, highlightFlag := lookFlags(fs)
	cloneTimeout := fs.Duration("clone-timeout", source.DefaultCloneTimeout, "longest time to clone a repository given as a URL")
	fs.Usage = func() {
		printf(stderr, "usage: repolapse record [options] -o FILE REPO\n\n")
		printf(stderr, "REPO is a folder, an https:// address, or a history file. The file is a GIF when it ends in .gif,\n")
		printf(stderr, "an MP4 video when it ends in .mp4. An MP4 is encoded by ffmpeg (with libx264), which must be in the\n")
		printf(stderr, "PATH; a GIF needs nothing. The picture is drawn by the program from the replay; the standard\n")
		printf(stderr, "output stays empty. A GIF with --duration auto is at most %.0f seconds long.\n\n", gifFormat.autoSeconds)
		printf(stderr, "The pictures show the names of authors and files as they are in the history. To publish\n")
		printf(stderr, "a file without them, write the history with `repolapse export --anonymize` and record that.\n\n")
		fs.PrintDefaults()
	}
	rest, err := parseInterspersed(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) != 1 {
		fs.Usage()
		return 2
	}
	fail := func(format string, a ...any) int {
		printf(stderr, "repolapse: "+format+"\n", a...)
		return 2
	}

	switch *outPath {
	case "":
		return fail("-o is needed: the file to write, ending in .gif or .mp4")
	case "-":
		return fail("-o - is not accepted: the file cannot be written to the standard output")
	}
	format, err := recordFormatOf(*outPath)
	if err != nil {
		return fail("%v", err)
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["fps"] {
		*fps = format.defaultFPS
	}
	if *fps < 1 || *fps > format.maxFPS {
		return fail("--fps must be from 1 to %d for a %s", format.maxFPS, format.name)
	}
	if !set["size"] {
		*size = format.defaultSize
	}
	width, height, err := parseRecordSize(*size)
	if err != nil {
		return fail("%v", err)
	}
	layout, err := raster.NewLayout(width, height)
	if err != nil {
		return fail("--size: %v", err)
	}
	if format.video && (width%2 != 0 || height%2 != 0) {
		return fail("--size: an MP4 needs both sides even, and %dx%d has an odd one", width, height)
	}
	pacing, err := paceOpts()
	if err != nil {
		return fail("%v", err)
	}
	if !validDuration(pacing) {
		return fail("--duration must be positive")
	}
	if !pacing.AutoDuration && pacing.Duration > 0 && pacing.Duration*float64(*fps) > maxRecordFrames {
		return fail("--duration is too long: a file has at most %d frames, which is %s seconds at %d frames a second",
			maxRecordFrames, strconv.FormatFloat(math.Floor(maxRecordFrames/float64(*fps)), 'f', -1, 64), *fps)
	}
	look, err := replay.ParseLook(*styleFlag, *sceneryFlag, *hudFlag)
	if err != nil {
		return fail("%v", err)
	}
	look.Highlight = *highlightFlag
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}

	prog := &progress{w: stderr, on: isTerminal(stderr)}
	interrupted := func() int {
		prog.clear()
		printf(stderr, "repolapse: interrupted\n")
		return exitInterrupted
	}

	// The font is read before anything else is: a file that is not one is
	// found at once, not after the history.
	var painterOpts []raster.Option
	if *fontPath != "" {
		f, err := raster.LoadFont(*fontPath)
		if err != nil {
			printf(stderr, "repolapse: --font %s: %v\n", truncateText(*fontPath, 200), err)
			return 1
		}
		painterOpts = append(painterOpts, raster.WithFont(f))
	}

	// ffmpeg is looked for before anything is made or read.
	var ffmpeg string
	if format.video {
		if ffmpeg, err = mp4.Find(ctx); err != nil {
			if ctx.Err() != nil {
				return interrupted()
			}
			return ffmpegMissing(stderr, err, runtime.GOOS)
		}
	}

	// The file is made before the history is read, so that a place that cannot
	// be written is known at once.
	tmp, err := createTemp(*outPath)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	defer tmp.discard()
	if format.video {
		// ffmpeg writes the file by its name: it must not be held open here.
		if err := tmp.release(); err != nil {
			printf(stderr, "repolapse: %v\n", err)
			return 1
		}
	}

	prog.message("reading the history of " + repoName(rest[0]) + "…")
	src, err := source.Open(ctx, rest[0], source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter})
	prog.clear()
	if ctx.Err() != nil {
		if err == nil {
			_ = src.Close()
		}
		return interrupted()
	}
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	reportFilter(stderr, src.Filtered)
	hist := src.History
	if err := look.Check(hist); err != nil {
		return loadFailed(stderr, err)
	}

	resolved := resolveRecordPacing(pacing, format, hist, *fps, stderr)
	rp := replay.New(hist, src.Meta.Name, resolved.Timing, *fps)
	rp.SetLook(look)
	rp.SetSize(layout.Cols, layout.Rows)
	steps := rp.Steps()

	painter, err := raster.NewPainter(layout, painterOpts...)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	sink, err := newSink(ctx, format, ffmpeg, tmp, layout, *fps)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	defer sink.Abort() // after Close it does nothing
	// writeFailed says why the file could not be written: an interrupt, or the error.
	writeFailed := func(msg string, a ...any) int {
		prog.clear()
		if ctx.Err() == nil {
			// An interrupt that reached the encoder may be seen before it
			// reaches us.
			select {
			case <-ctx.Done():
			case <-time.After(interruptGrace):
			}
		}
		if ctx.Err() != nil {
			return interrupted()
		}
		printf(stderr, "repolapse: "+msg+"\n", a...)
		return 1
	}
	for step := 1; step <= steps; step++ {
		if ctx.Err() != nil {
			return interrupted()
		}
		changed, err := painter.Paint(rp.Grid(step))
		if err == nil {
			err = sink.Add(painter.Image(), changed)
		}
		if err != nil {
			return writeFailed("%v", err)
		}
		prog.update(step, steps)
	}
	if ctx.Err() != nil {
		return interrupted()
	}
	prog.clear()
	if err := sink.Close(); err != nil {
		return writeFailed("%v", err)
	}
	if ctx.Err() != nil {
		return interrupted()
	}
	if err := tmp.commit(); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	var weight int64
	if info, err := os.Stat(*outPath); err == nil {
		weight = info.Size()
	}
	printf(stderr, "repolapse: wrote %s, %dx%d pixels, %.1f s, %s\n",
		*outPath, layout.Width, layout.Height, float64(steps)/float64(*fps), humanSize(weight))
	reportMissing(stderr, painter.Missing(), *fontPath != "")
	return 0
}

// resolveRecordPacing turns the pacing into frames and says what it chose. A
// GIF whose length comes from --duration auto is cut to the longest GIF the
// format allows, before the frames are computed; the line says the length that
// is used.
func resolveRecordPacing(p replay.Pacing, f recordFormat, h *history.History, fps int, stderr io.Writer) replay.Resolved {
	r := p.Resolve(h, fps)
	if r.AutoDuration && f.autoSeconds > 0 && r.Seconds > f.autoSeconds {
		auto := r.Seconds
		capped := p
		capped.AutoDuration, capped.Duration = false, f.autoSeconds
		r = capped.Resolve(h, fps)
		r.AutoDuration = true // the line says it did not come from --duration
		reportPacing(stderr, r)
		printf(stderr, "replay: --duration auto would give %s s; a %s is limited to %s s (--duration asks for more)\n",
			strconv.FormatFloat(auto, 'g', -1, 64), f.name, strconv.FormatFloat(f.autoSeconds, 'g', -1, 64))
		return r
	}
	reportPacing(stderr, r)
	return r
}

// tempFile is a file written under a temporary name, in the folder of the
// file it is for, and renamed when complete.
type tempFile struct {
	f     *os.File // nil once closed
	name  string   // empty once renamed or removed
	final string
}

// createTemp makes the temporary file of path. A path that is a folder, or in
// a folder that does not exist, is refused.
func createTemp(path string) (*tempFile, error) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil, fmt.Errorf("%s is a folder: -o is the file to write", path)
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the folder of %s does not exist", path)
	}
	for range 10 {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		name := filepath.Join(dir, ".repolapse-"+hex.EncodeToString(b[:])+".tmp")
		// The permissions of a file made with os.Create: 0666 less the umask.
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", path, err)
		}
		return &tempFile{f: f, name: name, final: path}, nil
	}
	return nil, fmt.Errorf("cannot make a temporary file next to %s", path)
}

// release closes the file and keeps its name, for a program that writes the
// file by name: on Windows a file held open here could not be written, or
// renamed, by anyone else.
func (t *tempFile) release() error {
	if t.f == nil {
		return nil
	}
	err := t.f.Close()
	t.f = nil
	if err != nil {
		return fmt.Errorf("%s: %w", t.final, err)
	}
	return nil
}

// commit closes the file and puts it in place of the final one, which is
// replaced.
func (t *tempFile) commit() error {
	if t.name == "" {
		return nil
	}
	err := t.release()
	if err == nil {
		err = os.Rename(t.name, t.final)
	}
	if err != nil {
		t.discard()
		return fmt.Errorf("%s: %w", t.final, err)
	}
	t.name = ""
	return nil
}

// discard closes and removes the file if it was not committed. It can be
// called more than once.
func (t *tempFile) discard() {
	if t.f != nil {
		_ = t.f.Close()
		t.f = nil
	}
	if t.name != "" {
		_ = os.Remove(t.name)
		t.name = ""
	}
}

// progress shows the share of the work done on one line, when on.
type progress struct {
	w    io.Writer
	on   bool
	last int
	used bool
}

// message shows a line that clear erases.
func (p *progress) message(s string) {
	if p.on {
		printf(p.w, "\r%s", s)
		p.used = true
	}
}

// update shows done of total as a percentage, when the number changed.
func (p *progress) update(done, total int) {
	if !p.on || total < 1 {
		return
	}
	pct := done * 100 / total
	if pct == p.last && p.used {
		return
	}
	p.last = pct
	p.used = true
	printf(p.w, "\rrecording: %d%%", pct)
}

// clear erases the line.
func (p *progress) clear() {
	if p.on && p.used {
		printf(p.w, "\r%s\r", strings.Repeat(" ", 60))
	}
	p.used = false
	p.last = 0
}

// interruptGrace is how long a failure of the encoder waits to see whether it
// came from the interrupt that is on its way to the program.
const interruptGrace = 300 * time.Millisecond

// frameSink takes the frames of the file as they are made.
type frameSink interface {
	// Add takes the picture and the rectangle that changed since the last one.
	Add(img *image.RGBA, changed image.Rectangle) error
	// Close ends the file; the data is written when it returns.
	Close() error
	// Abort stops whatever runs; it does nothing after Close.
	Abort()
}

// gifSink writes a GIF to the temporary file.
type gifSink struct{ w *gif.Writer }

func (g gifSink) Add(img *image.RGBA, changed image.Rectangle) error { return g.w.Add(img, changed) }
func (g gifSink) Close() error                                       { return g.w.Close() }
func (g gifSink) Abort()                                             {}

// mp4Sink gives the frames to ffmpeg, which writes the temporary file.
type mp4Sink struct{ e *mp4.Encoder }

func (m mp4Sink) Add(img *image.RGBA, _ image.Rectangle) error { return m.e.WriteFrame(img.Pix) }
func (m mp4Sink) Close() error                                 { return m.e.Close() }
func (m mp4Sink) Abort()                                       { m.e.Abort() }

func newSink(ctx context.Context, f recordFormat, ffmpeg string, tmp *tempFile, l raster.Layout, fps int) (frameSink, error) {
	if f.video {
		e, err := mp4.Start(ctx, ffmpeg, mp4.Options{Width: l.Width, Height: l.Height, FPS: fps, Output: tmp.name})
		if err != nil {
			return nil, err
		}
		return mp4Sink{e}, nil
	}
	w, err := gif.NewWriter(tmp.f, l.Width, l.Height, fps)
	if err != nil {
		return nil, err
	}
	return gifSink{w}, nil
}

// ffmpegMissing says that an MP4 cannot be made, and how to get what is
// needed, and gives the exit status: 127, as for a program that is not there.
// An ffmpeg that is there but cannot be run is another failure, status 1.
func ffmpegMissing(stderr io.Writer, err error, goos string) int {
	switch {
	case errors.Is(err, mp4.ErrNotFound):
		printf(stderr, "repolapse: an MP4 needs ffmpeg, which was not found in the PATH.\n")
	case errors.Is(err, mp4.ErrNoEncoder):
		printf(stderr, "repolapse: an MP4 needs an ffmpeg with the libx264 encoder, and the one in the PATH has none.\n")
	default:
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	printf(stderr, "%s\nA file that ends in .gif needs nothing: repolapse writes it by itself.\n", ffmpegAdvice(goos))
	return 127
}

// ffmpegAdvice says how to install ffmpeg on a system, by the name Go gives it.
func ffmpegAdvice(goos string) string {
	switch goos {
	case "darwin":
		return "Install it with Homebrew: brew install ffmpeg"
	case "windows":
		return "Install it with Scoop (scoop install ffmpeg) or with winget (winget install ffmpeg)"
	case "linux":
		return "Install it with your package manager: sudo apt install ffmpeg (Debian, Ubuntu), sudo dnf install ffmpeg (Fedora), sudo pacman -S ffmpeg (Arch)"
	}
	return "Install it with your package manager, or from https://ffmpeg.org/download.html"
}

// reportMissing says, in one line, how many different characters had no glyph
// and were drawn as empty boxes, and names --font. It does nothing when none
// was.
func reportMissing(stderr io.Writer, missing []rune, withFont bool) {
	if len(missing) == 0 {
		return
	}
	var codes []string
	for i, r := range missing {
		if i == 5 {
			codes = append(codes, "…")
			break
		}
		codes = append(codes, fmt.Sprintf("U+%04X", r))
	}
	what, have := "characters have", "them"
	if len(missing) == 1 {
		what, have = "character has", "it"
	}
	hint := "--font FILE names a font that has " + have + ", such as one with Chinese, Japanese or Korean"
	if withFont {
		hint = "the font of --font does not have " + have + " either: try another one"
	}
	printf(stderr, "repolapse: %d different %s no glyph and %s drawn as an empty box (%s); %s\n",
		len(missing), what, map[bool]string{true: "is", false: "are"}[len(missing) == 1], strings.Join(codes, " "), hint)
}
