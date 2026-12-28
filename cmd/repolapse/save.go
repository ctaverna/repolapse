package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/out/gif"
	"github.com/ctaverna/repolapse/internal/out/mp4"
	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/source"
)

// A recordFormat is what the extension of the output chooses.
type recordFormat struct {
	name        string
	defaultSize string
	defaultFPS  int
	maxFPS      int
	// autoSeconds is the longest replay that --duration auto gives; 0 is no limit.
	autoSeconds float64
	// video is a format that needs ffmpeg, and whose sides must be even.
	video bool
	// crf is the quality of a video: 0 gives the one of the encoder, 20.
	crf int
	// picture is a format of one picture: the final one, or that of --at.
	picture bool
}

// gifFormat is the animated image. A GIF grows by 0.2 to 0.3 MB a second, so
// --duration auto stops at 20 seconds.
var gifFormat = recordFormat{name: "GIF", defaultSize: "800x448", defaultFPS: 12, maxFPS: 50, autoSeconds: 20}

// mp4Format is the video, which ffmpeg writes. A video can be long: --duration
// auto is not cut.
var mp4Format = recordFormat{name: "MP4", defaultSize: "1080p", defaultFPS: 24, maxFPS: 60, video: true}

// pngFormat is one picture. Its size and rates are those of an MP4: the rates
// decide the frames, and the picture is one of them.
var pngFormat = recordFormat{name: "PNG", defaultSize: "1080p", defaultFPS: 24, maxFPS: 60, picture: true}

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
// case. A file that ends in none of the three, and -o -, are refused.
func recordFormatOf(path string) (recordFormat, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".gif":
		return gifFormat, nil
	case ".mp4":
		return mp4Format, nil
	case ".png":
		return pngFormat, nil
	default:
		return recordFormat{}, fmt.Errorf("-o must be a file ending in .mp4, .gif or .png, not %q", truncateText(path, 60))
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

// saveRequest is what is asked of a file, after the options are checked.
type saveRequest struct {
	repo   string
	path   string
	format recordFormat
	fps    int
	layout raster.Layout
	// font is the file of the font of --font, empty when none.
	font   string
	pacing replay.Pacing
	look   replay.Look
	source source.Options
	// at is the day of the picture, YYYY-MM-DD; empty is the final picture.
	// Only a picture has one.
	at string
	// hudGiven says that --hud was written. The final picture has the summary
	// on it when it was not.
	hudGiven bool
}

// saveReplay writes the replay to a file: the history is read, drawn frame
// by frame and given to the encoder of the format. Ctrl+C stops it, with no
// file left.
func saveReplay(ctx context.Context, req saveRequest, stderr io.Writer) int {
	format, layout, fps := req.format, req.layout, req.fps
	look := req.look
	if format.picture && req.at == "" && !req.hudGiven {
		look = look.WithSummary()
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
	if req.font != "" {
		f, err := raster.LoadFont(req.font)
		if err != nil {
			printf(stderr, "repolapse: --font %s: %v\n", truncateText(req.font, 200), err)
			return 1
		}
		painterOpts = append(painterOpts, raster.WithFont(f))
	}

	// ffmpeg is looked for before anything is made or read.
	var ffmpeg string
	if format.video {
		var err error
		if ffmpeg, err = mp4.Find(ctx); err != nil {
			if ctx.Err() != nil {
				return interrupted()
			}
			return ffmpegMissing(stderr, err, runtime.GOOS)
		}
	}

	// The file is made before the history is read, so that a place that cannot
	// be written is known at once.
	tmp, err := createTemp(req.path)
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

	prog.message("reading the history of " + repoName(req.repo) + "…")
	src, err := source.Open(ctx, req.repo, req.source)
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

	resolved := resolveRecordPacing(req.pacing, format, hist, fps, stderr)
	rp := replay.New(hist, src.Meta.Name, resolved.Timing, fps)
	rp.SetLook(look)
	rp.SetSize(layout.Cols, layout.Rows)
	// A video or a GIF has every step; a picture has one.
	first, last := 1, rp.Steps()
	if format.picture {
		first = last
		if req.at != "" {
			step, ok := rp.StepAt(req.at)
			if !ok {
				printf(stderr, "repolapse: no frame at or after %s (the replay ends on %s)\n", req.at, hist.Commits[len(hist.Commits)-1].Date)
				return 1
			}
			first, last = step, step
		}
	}

	painter, err := raster.NewPainter(layout, painterOpts...)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	sink, err := newSink(ctx, format, ffmpeg, tmp, layout, fps)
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
	for step := first; step <= last; step++ {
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
		prog.update(step-first+1, last-first+1)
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
	if info, err := os.Stat(req.path); err == nil {
		weight = info.Size()
	}
	if format.picture {
		printf(stderr, "repolapse: wrote %s, %dx%d pixels, %s\n", req.path, layout.Width, layout.Height, humanSize(weight))
	} else {
		printf(stderr, "repolapse: wrote %s, %dx%d pixels, %.1f s, %s\n",
			req.path, layout.Width, layout.Height, float64(last)/float64(fps), humanSize(weight))
	}
	reportMissing(stderr, painter.Missing(), req.font != "")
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

// pngSink keeps the one picture of a PNG file, and writes it when the file is
// closed.
type pngSink struct {
	w   io.Writer
	img *image.RGBA
}

func (p *pngSink) Add(img *image.RGBA, _ image.Rectangle) error {
	p.img = img
	return nil
}

func (p *pngSink) Close() error {
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return enc.Encode(p.w, p.img)
}

func (p *pngSink) Abort() {}

func newSink(ctx context.Context, f recordFormat, ffmpeg string, tmp *tempFile, l raster.Layout, fps int) (frameSink, error) {
	if f.video {
		e, err := mp4.Start(ctx, ffmpeg, mp4.Options{Width: l.Width, Height: l.Height, FPS: fps, CRF: f.crf, Output: tmp.name})
		if err != nil {
			return nil, err
		}
		return mp4Sink{e}, nil
	}
	if f.picture {
		return &pngSink{w: tmp.f}, nil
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
	return ffmpegMissingWith(stderr, err, goos, "A file that ends in .gif needs nothing: repolapse writes it by itself.")
}

// ffmpegMissingWith is ffmpegMissing with the last line, which says what needs no ffmpeg, as the command has it.
func ffmpegMissingWith(stderr io.Writer, err error, goos, last string) int {
	switch {
	case errors.Is(err, mp4.ErrNotFound):
		printf(stderr, "repolapse: an MP4 needs ffmpeg, which was not found in the PATH.\n")
	case errors.Is(err, mp4.ErrNoEncoder):
		printf(stderr, "repolapse: an MP4 needs an ffmpeg with the libx264 encoder, and the one in the PATH has none.\n")
	default:
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	printf(stderr, "%s\n%s\n", ffmpegAdvice(goos), last)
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
