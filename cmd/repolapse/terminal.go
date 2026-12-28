package main

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	tcolor "github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/plain"
	"github.com/ctaverna/repolapse/internal/raster"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene/territory"
	"github.com/ctaverna/repolapse/internal/source"
)

// terminalHelp is what terminal says about itself.
var terminalHelp = helpText{
	usage: "[terminal] [options] REPO",
	intro: "REPO is a folder, an https:// address or a history file. Without -o the replay is played in the\n" +
		"terminal, or printed as text with --plain or when the output is not a terminal. With -o FILE it is\n" +
		"saved: a video (.mp4, needs ffmpeg with libx264 in the PATH), an animated image (.gif, needs nothing)\n" +
		"or one picture (.png).",
	outro: "A file written by -o shows the names of authors and files as they are in the history. To publish\n" +
		"one without them, write the history with \"repolapse export --anonymize\" and draw that.\n" +
		"A folder with the name of a command is given as a path (./terminal).",
	more: "Run \"repolapse help\" for the commands, or \"repolapse terminal -h\" for the options.",
}

// interrupts is the context of a command that Ctrl+C stops.
func interrupts() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// runTerminal shows the history of a repository, drawn with characters.
func runTerminal(args []string, stdout, stderr io.Writer) int {
	return terminalWith(interrupts, args, stdout, stderr)
}

// terminalWith is runTerminal with the way to make the context that says when
// to stop, which a file needs and the replay does not.
func terminalWith(newContext func() (context.Context, context.CancelFunc), args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("repolapse terminal", stderr)
	fs.applies = terminalApplies
	showVersion := fs.Bool("version", false, "print the version and exit")
	fs.in(groupOther, "version")
	since, until := dateFlags(fs)
	compileFilter := filterFlags(fs)
	styleFlag, sceneryFlag, hudFlag, highlightFlag := lookFlags(fs)
	paceOpts := paceFlags(fs)
	fps := fs.Int("fps", 0, "frames per second: 1 to 60 for an MP4 and a PNG, 1 to 50 for a GIF (default 24, 12 for a GIF)")
	plainMode := fs.Bool("plain", false, "print the frames as text instead of drawing them (also when the output is not a terminal)")
	color := fs.String("color", "auto", "colours: auto, truecolor, 256, 16 or none (default auto)")
	fs.in(groupDrawn, "fps", "plain", "color")
	outPath := fs.String("o", "", "save what would be shown to this `file`; its extension chooses the format: .mp4, .gif or .png")
	size := fs.String("size", "", "size of the picture in pixels: `WxH`, or "+sizeNames()+"\n"+
		"(from 640x384 to 3840 on a side, even for an MP4; default 1080p, 800x448 for a GIF)")
	fontPath := fs.String("font", "", "a TrueType or OpenType font `file` (.ttf, .otf, .ttc) for the characters the built-in font does not have,\n"+
		"such as Chinese, Japanese and Korean; the first font of a collection is used. Fonts of the system are not looked for")
	at := fs.String("at", "", "save the first frame that shows a commit of this `date` (YYYY-MM-DD) or later, instead of the picture that stays at the end")
	fs.in(groupSaved, "o", "size", "font", "at")
	cloneTimeout := cloneFlag(fs)

	rest, status, done := fs.parse(args, terminalHelp, stdout, stderr)
	if done {
		return status
	}
	if *showVersion {
		printf(stdout, "repolapse %s\n", versionString())
		return 0
	}
	if len(rest) != 1 {
		terminalHelp.mistake(stderr)
		return 2
	}
	fail := func(format string, a ...any) int {
		printf(stderr, "repolapse: "+format+"\n", a...)
		return 2
	}

	// What the options are checked against: where the replay goes.
	toFile := fs.given("o")
	var format recordFormat
	kind := outScreen
	switch {
	case toFile:
		var err error
		if format, err = recordFormatOf(*outPath); err != nil {
			return fail("%v", err)
		}
		kind = outVideo
		if format.picture {
			kind = outPicture
		}
	case *plainMode || !isTerminal(stdout):
		kind = outText
	}
	if err := fs.checkApplies(kind); err != nil {
		return fail("%v", err)
	}

	if !fs.given("fps") {
		*fps = defaultFPS
		if toFile {
			*fps = format.defaultFPS
		}
	}
	if toFile {
		if *fps < 1 || *fps > format.maxFPS {
			return fail("--fps must be from 1 to %d for a %s", format.maxFPS, format.name)
		}
	} else if *fps < 1 {
		return fail("--fps must be at least 1")
	}
	var layout raster.Layout
	if toFile {
		if !fs.given("size") {
			*size = format.defaultSize
		}
		width, height, err := parseRecordSize(*size)
		if err != nil {
			return fail("%v", err)
		}
		if layout, err = raster.NewLayout(width, height); err != nil {
			return fail("--size: %v", err)
		}
		if format.video && (width%2 != 0 || height%2 != 0) {
			return fail("--size: an MP4 needs both sides even, and %dx%d has an odd one", width, height)
		}
	}
	pacing, err := paceOpts()
	if err != nil {
		return fail("%v", err)
	}
	if !validDuration(pacing) {
		return fail("--duration must be positive")
	}
	if toFile && !pacing.AutoDuration && pacing.Duration > 0 && pacing.Duration*float64(*fps) > maxRecordFrames {
		return fail("--duration is too long: a file has at most %d frames, which is %s seconds at %d frames a second",
			maxRecordFrames, strconv.FormatFloat(math.Floor(maxRecordFrames/float64(*fps)), 'f', -1, 64), *fps)
	}
	if fs.given("at") {
		if _, err := time.Parse("2006-01-02", *at); err != nil {
			return fail("--at must be a date like 2024-03-29, not %q", truncateText(*at, 40))
		}
	}

	if _, err := tcolor.ParseMode(*color, os.Getenv, false); err != nil {
		return fail("%v", err)
	}
	if s := strings.ToLower(strings.TrimSpace(*styleFlag)); s == "authors" || s == "sediments" {
		return fail("--style %s is a view of the web page: repolapse arcade --style %s shows it; here the styles are %s", s, s, strings.Join(replay.Styles, ", "))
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
	opts := source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter}

	if toFile {
		ctx, stop := newContext()
		defer stop()
		return saveReplay(ctx, saveRequest{
			repo: rest[0], path: *outPath, format: format, fps: *fps, layout: layout, font: *fontPath,
			pacing: pacing, look: look, source: opts, at: *at, hudGiven: fs.given("hud"),
		}, stderr)
	}
	if kind == outScreen {
		return runPlay(rest[0], opts, pacing, *fps, *color, look, stdout.(*os.File), stderr)
	}
	return runPlain(rest[0], opts, pacing, *fps, look, stdout, stderr)
}

// repoName is what the header calls a repository: the name of its folder.
func repoName(path string) string { return source.DirName(path) }

// runPlain loads a history and prints its frames as text.
func runPlain(repo string, opts source.Options, pacing replay.Pacing, fps int, look replay.Look, stdout, stderr io.Writer) int {
	src, err := source.Open(context.Background(), repo, opts)
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	if isTerminal(stderr) {
		reportFilter(stderr, src.Filtered)
	}
	h := src.History
	if err := look.Check(h); err != nil {
		return loadFailed(stderr, err)
	}
	resolved := pacing.Resolve(h, fps)
	if isTerminal(stderr) {
		reportPacing(stderr, resolved)
	}
	if look.IsMap() {
		err = plain.WriteMap(stdout, look.Build(h, "", resolved.Timing, fps).(*territory.Map), resolved.Frames)
	} else {
		err = plain.Write(stdout, replay.Build(h, "", resolved.Timing, fps), resolved.Frames)
	}
	if err != nil {
		// A closed pipe (`| head`) is not worth a message.
		if !errors.Is(err, io.ErrClosedPipe) && !isBrokenPipe(err) {
			printf(stderr, "repolapse: %v\n", err)
		}
		return 1
	}
	return 0
}
