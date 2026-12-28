package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/arcade"
	"github.com/ctaverna/repolapse/internal/browser"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/source"
)

// An arcadeFormat is what a file of arcade has that its extension chooses. The size and the rate are here and
// nowhere else, so that they can become options later.
type arcadeFormat struct {
	name string
	// what is how a message calls the file.
	what          string
	width, height int
	// fps is the frames a second of a video or a GIF; a picture has none.
	fps int
	// autoSeconds is the longest show that --duration auto gives; 0 is no limit.
	autoSeconds float64
	// video is a format that ffmpeg writes.
	video bool
	// crf is the quality of a video (R3.6): 23, lighter than the 20 of the terminal with no loss that can be seen.
	crf int
	// imageType is how the page gives its frames: jpeg for a video, which loses colour in H.264 anyway, or png.
	imageType string
}

var (
	arcadePNG = arcadeFormat{name: "PNG", what: "a picture", width: 1920, height: 1080, imageType: "png"}
	arcadeMP4 = arcadeFormat{name: "MP4", what: "a video", width: 1920, height: 1080, fps: 30, video: true, crf: 23, imageType: "jpeg"}
	arcadeGIF = arcadeFormat{name: "GIF", what: "a GIF", width: 576, height: 324, fps: 8, autoSeconds: 15, imageType: "png"}
)

// holdSeconds is how long the last picture of a video or a GIF is held.
const holdSeconds = 2

func (f arcadeFormat) describe() string {
	if f.fps == 0 {
		return fmt.Sprintf("%dx%d pixels", f.width, f.height)
	}
	return fmt.Sprintf("%dx%d pixels, %d frames a second", f.width, f.height, f.fps)
}

// stepsBefore is the number of steps of the show before frame n (from 1) at fps frames a second: round(60n/fps) -
// round(60(n-1)/fps), the rule of the delays of a GIF. A frame comes after a whole number of steps, and the error of
// the rounding does not add up: after n frames there are round(60n/fps) steps.
func stepsBefore(n, fps int) int {
	at := func(n int) int { return (2*stepsPerSecond*n + fps) / (2 * fps) }
	return at(n) - at(n-1)
}

// stepsPerSecond is the steps of the show in a second, as the page counts them.
const stepsPerSecond = 60

// lookForBrowser finds the browser that draws. A test puts a stand-in in its place, so that a real one is never started.
var lookForBrowser = browser.Find

// pageWait is how long the page of a capture has to start; browserOptions are how the browser is run. Tests make
// them shorter.
var (
	pageWait       = browser.DefaultTimeout
	browserTimeout = time.Duration(0)
	browserGrace   = time.Duration(0)
)

// browserMissing says that a file cannot be made, and how to get what is needed, and gives the exit status: 127,
// as for a program that is not there.
func browserMissing(stderr io.Writer, err error, what string) int {
	var named *browser.NamedError
	if errors.As(err, &named) {
		printf(stderr, "repolapse: --browser %s: %v\nName another, or leave --browser out to use the one that is found.\n"+
			"A file that ends in .html needs no browser.\n", truncateText(named.Name, 200), named.Err)
		return 127
	}
	printf(stderr, "repolapse: saving %s needs Google Chrome, Chromium or Microsoft Edge, and none was found.\n"+
		"Name one with --browser FILE, or install one. A file that ends in .html needs no browser.\n", what)
	return 127
}

// What the page is asked, by the names of the entry of the capture (capture.js).
const (
	readyScript = `(window.arcade && window.arcade.capture) ? "ready" : /could not/.test((document.getElementById("how") || {}).textContent || "") ? "failed" : "wait"`
	beginScript = `window.arcade.capture.begin(%d,%d)`
	goToScript  = `window.arcade.capture.goTo(%s)`
	frameScript = `window.arcade.capture.frame(%d,%q)`
)

// begun is what the page says when the capture begins.
type begun struct {
	WebGL2   bool `json:"webgl2"`
	Software bool `json:"software"`
}

// reached is what the page says when it has gone to a place.
type reached struct {
	Steps   int  `json:"steps"`
	Reached bool `json:"reached"`
}

// framed is a frame, as the page gives it.
type framed struct {
	Data     string `json:"data"`
	Finished bool   `json:"finished"`
}

// capturer is the page that is being captured.
type capturer struct {
	b      *browser.Browser
	width  int
	height int
}

// open puts the page in the browser and waits until it can be captured.
func (c *capturer) open(ctx context.Context, page []byte) error {
	if err := c.b.Open(ctx, page); err != nil {
		return err
	}
	deadline := time.Now().Add(pageWait)
	for {
		var state string
		if err := c.b.EvalInto(ctx, readyScript, &state); err != nil {
			return err
		}
		switch state {
		case "ready":
			return nil
		case "failed":
			return &browser.PageError{Text: "the page could not read its data"}
		}
		if time.Now().After(deadline) {
			return &browser.PageError{Text: "the page did not start in " + pageWait.Round(time.Millisecond).String()}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (c *capturer) begin(ctx context.Context) (b begun, err error) {
	err = c.b.EvalInto(ctx, fmt.Sprintf(beginScript, c.width, c.height), &b)
	return b, err
}

// goTo goes to an interval, or to the end of the show when interval is negative, and makes no drawing on the way.
func (c *capturer) goTo(ctx context.Context, interval int) error {
	arg := "null"
	if interval >= 0 {
		arg = strconv.Itoa(interval)
	}
	var r reached
	if err := c.b.EvalInto(ctx, fmt.Sprintf(goToScript, arg), &r); err != nil {
		return err
	}
	if !r.Reached {
		return &browser.PageError{Text: "the show did not reach the place it was sent to, after " + strconv.Itoa(r.Steps) + " steps"}
	}
	return nil
}

// frame makes the steps, draws, and gives the picture with its text as the page encoded it (base64, after the comma of
// a data address), and whether the show has ended with its text at rest.
func (c *capturer) frame(ctx context.Context, steps int, kind string) (data string, finished bool, err error) {
	var f framed
	if err := c.b.EvalInto(ctx, fmt.Sprintf(frameScript, steps, kind), &f); err != nil {
		return "", false, err
	}
	return f.Data, f.Finished, nil
}

// decode reads a frame that the page gave, and checks that it has the size of the file.
func (c *capturer) decode(data, kind string) (*image.RGBA, error) {
	raw, err := base64.StdEncoding.DecodeString(data[strings.IndexByte(data, ',')+1:])
	if err != nil {
		return nil, &browser.Error{What: "said what was not expected: a picture that is not base64"}
	}
	var img image.Image
	if kind == "jpeg" {
		img, err = jpeg.Decode(bytes.NewReader(raw))
	} else {
		img, err = png.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, &browser.Error{What: "said what was not expected: a picture that cannot be read: " + err.Error()}
	}
	if b := img.Bounds(); b.Dx() != c.width || b.Dy() != c.height {
		return nil, &browser.Error{What: fmt.Sprintf("said what was not expected: a picture of %dx%d pixels, not %dx%d", b.Dx(), b.Dy(), c.width, c.height)}
	}
	return toRGBA(img), nil
}

// toRGBA gives the picture as the encoders take it.
func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// sent is a frame on its way from the page to the encoder.
type sent struct {
	data string
	last bool
}

// maxFrames is the most frames a show of this many seconds may have: far more than any show needs, so that one that
// never ends is stopped.
func maxFrames(seconds float64, fps int) int { return int((2*seconds + 120) * float64(fps)) }

// frameLimit is maxFrames, as a variable so that a test can make a show that never ends short.
var frameLimit = maxFrames

// foreseenFrames is the frames that a show of this many seconds is expected to have: its length, and then its title,
// the pause and the whole section.
func foreseenFrames(seconds float64, fps int) int { return int((seconds + 6) * float64(fps)) }

// progressShare is the frame to show the progress of, for frame n of a show that is expected to have foreseen: never
// the last of them, so that the percentage does not pass the end before the end comes, and never goes back.
func progressShare(n, foreseen int) int { return min(n, foreseen-1) }

// record plays the show from its first step and gives every frame to the sink: the page draws one while the sink
// takes the one before, so that two are in memory at most. The last frame, the first that says the show has ended,
// is given again for two seconds and is not drawn again. A failure of either side ends both. It gives the number of
// frames given to the sink. cancel ends the context that the page works in.
func (c *capturer) record(ctx context.Context, cancel context.CancelFunc, sink frameSink, f arcadeFormat, seconds float64, prog *progress) (int, error) {
	frames := make(chan sent)
	done := make(chan struct{})
	var sinkErr error
	var given int
	go func() {
		defer close(done)
		for it := range frames {
			if sinkErr != nil {
				continue // the other side has stopped: take what is sent and drop it
			}
			img, err := c.decode(it.data, f.imageType)
			if err == nil {
				err = sink.Add(img, img.Bounds())
				given++
			}
			for i := 0; err == nil && it.last && i < holdSeconds*f.fps; i++ {
				err = sink.Add(img, image.Rectangle{})
				given++
			}
			if err != nil {
				sinkErr = err
				cancel()
			}
		}
	}()
	err := c.play(ctx, frames, f, seconds, prog)
	close(frames)
	<-done
	if sinkErr != nil {
		return given, sinkErr
	}
	return given, err
}

// play draws the frames of the show and sends them, until one says the show has ended.
func (c *capturer) play(ctx context.Context, frames chan<- sent, f arcadeFormat, seconds float64, prog *progress) error {
	// The percentage is of the length foreseen.
	foreseen := foreseenFrames(seconds, f.fps)
	limit := frameLimit(seconds, f.fps)
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if n > limit {
			return &browser.PageError{Text: fmt.Sprintf("the show did not end in %d frames", limit)}
		}
		data, finished, err := c.frame(ctx, stepsBefore(n, f.fps), f.imageType)
		if err != nil {
			return err
		}
		select {
		case frames <- sent{data: data, last: finished}:
		case <-ctx.Done():
			return ctx.Err()
		}
		prog.update(progressShare(n, foreseen), foreseen)
		if finished {
			return nil
		}
	}
}

// saveArcade writes a picture of the end of the show, or of the day of --at, or the whole show as a video or a
// GIF. The program makes the page, plays it in a browser that shows no window, and takes the pictures one by
// one. Ctrl+C stops it with no file left, no browser, no ffmpeg and no temporary folder.
func saveArcade(ctx context.Context, req pageRequest, stderr io.Writer) int {
	format := req.format
	prog := &progress{w: stderr, on: isTerminal(stderr)}
	interrupted := func() int {
		prog.clear()
		printf(stderr, "repolapse: interrupted\n")
		return exitInterrupted
	}
	// rctx ends when the program is interrupted, and when one side of the recording fails.
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// failed says why the file could not be made: an interrupt, or the error.
	failed := func(err error, b *browser.Browser) int {
		prog.clear()
		if ctx.Err() == nil {
			// An interrupt that reached a program may be seen before it reaches us.
			select {
			case <-ctx.Done():
			case <-time.After(interruptGrace):
			}
		}
		if ctx.Err() != nil {
			return interrupted()
		}
		printf(stderr, "repolapse: %v\n", err)
		var pe *browser.PageError
		if b != nil && errors.As(err, &pe) {
			if problems := b.Problems(); problems != "" {
				printf(stderr, "the page said:\n%s\n", problems)
			}
		}
		return 1
	}

	// The file is made before the history is read, so that a place that cannot be written is known at once.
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
	length := req.length
	if length.Auto && format.autoSeconds > 0 {
		// A GIF of the length that --duration auto gives would be too heavy: it is cut before the page is made, so
		// that its keywords are those of the length it has.
		if auto := arcade.AutoSeconds(src.History.Commits); auto > format.autoSeconds {
			length = arcade.Length{Seconds: format.autoSeconds}
			printf(stderr, "repolapse: --duration auto would give %s s of history; a %s has at most %s s of it, plus the title and the end (--duration asks for more)\n",
				strconv.FormatFloat(auto, 'g', -1, 64), format.name, strconv.FormatFloat(format.autoSeconds, 'g', -1, 64))
		}
	}
	data, err := arcade.BuildWith(src.History, src.Meta.Name, arcade.Options{Length: length, Highlight: req.highlight, Hidden: req.hidden})
	if err != nil {
		return loadFailed(stderr, err)
	}
	interval := -1 // the end of the show
	if req.at != "" {
		day, _ := time.Parse("2006-01-02", req.at) // checked with the options
		last := lastCommitDay(src.History.Commits)
		if day.After(last) {
			printf(stderr, "repolapse: no commit on or after %s: the last one is on %s\n", req.at, last.Format("2006-01-02"))
			return 1
		}
		interval = data.IntervalOfDay(day)
	}
	var page bytes.Buffer
	if err := arcade.WritePage(&page, data, req.view); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	if ctx.Err() != nil {
		return interrupted()
	}

	prog.message("starting the browser…")
	b, err := browser.Start(rctx, browser.Options{Path: req.browser, Timeout: browserTimeout, Grace: browserGrace})
	if err != nil {
		return failed(err, nil)
	}
	// After an error or Ctrl+C the browser is killed at once, since a busy page would keep it for the whole grace
	// (R6.2); a run that went well has closed it already.
	defer func() { _ = b.Kill() }()
	c := &capturer{b: b, width: format.width, height: format.height}
	if err := c.open(rctx, page.Bytes()); err != nil {
		return failed(err, b)
	}
	started, err := c.begin(rctx)
	if err != nil {
		return failed(err, b)
	}
	prog.clear()
	reportLights(stderr, started, req.hidden)

	var img *image.RGBA
	var frames int
	if format.fps == 0 {
		prog.message("drawing…")
		if err := c.goTo(rctx, interval); err != nil {
			return failed(err, b)
		}
		data, _, err := c.frame(rctx, 0, format.imageType)
		if err == nil {
			img, err = c.decode(data, format.imageType)
		}
		if err != nil {
			return failed(err, b)
		}
		prog.clear()
	} else {
		sink, err := newSink(ctx, recordFormat{video: format.video, crf: format.crf}, req.ffmpeg, tmp, raster.Layout{Width: format.width, Height: format.height}, format.fps)
		if err != nil {
			printf(stderr, "repolapse: %v\n", err)
			return 1
		}
		defer sink.Abort() // after Close it does nothing
		if frames, err = c.record(rctx, cancel, sink, format, data.Seconds, prog); err != nil {
			return failed(err, b)
		}
		prog.clear()
		if err := b.Close(); err != nil {
			printf(stderr, "repolapse: %v\n", err)
			return 1
		}
		if err := sink.Close(); err != nil {
			return failed(err, nil)
		}
	}
	if ctx.Err() != nil {
		return interrupted()
	}
	if format.fps == 0 {
		if err := b.Close(); err != nil {
			printf(stderr, "repolapse: %v\n", err)
			return 1
		}
		// The encoding takes seconds: it stops at its next write after Ctrl+C (R6.2).
		sink := &pngSink{w: ctxWriter{rctx, tmp.f}}
		_ = sink.Add(img, img.Bounds())
		if err := sink.Close(); err != nil {
			if ctx.Err() != nil {
				return interrupted()
			}
			printf(stderr, "repolapse: %v\n", err)
			return 1
		}
		if ctx.Err() != nil {
			return interrupted()
		}
	}
	if err := tmp.commit(); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	var weight int64
	if info, err := os.Stat(req.path); err == nil {
		weight = info.Size()
	}
	if format.fps == 0 {
		printf(stderr, "repolapse: wrote %s, %dx%d pixels, %s\n", req.path, format.width, format.height, humanSize(weight))
	} else {
		printf(stderr, "repolapse: wrote %s, %dx%d pixels, %.1f s (%d frames), %s\n",
			req.path, format.width, format.height, float64(frames)/float64(format.fps), frames, humanSize(weight))
	}
	return 0
}

// lastCommitDay is the day, in UTC, of the last commit.
func lastCommitDay(commits []history.Commit) time.Time {
	var last int64
	for i := range commits {
		last = max(last, commits[i].CTime)
	}
	return time.Unix(last, 0).UTC().Truncate(24 * time.Hour)
}

// reportLights says, in one line, that the drawing is slower or has no lights, when the browser cannot draw as the
// page would in a window.
func reportLights(stderr io.Writer, b begun, hidden []string) {
	switch {
	case !b.WebGL2 && !slices.Contains(hidden, "lights"):
		printf(stderr, "repolapse: the browser cannot draw the lights (it has no WebGL 2): the file has the plain picture; --scenery none leaves them out on purpose\n")
	case b.Software:
		printf(stderr, "repolapse: no graphics card that the browser can use was found: the lights are drawn by the processor, which is slower\n")
	}
}

// ctxWriter is a writer that fails once its context has ended, so that a long encoding stops.
type ctxWriter struct {
	ctx context.Context
	w   io.Writer
}

func (c ctxWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}
