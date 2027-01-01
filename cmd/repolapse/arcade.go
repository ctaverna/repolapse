package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/arcade"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/out/mp4"
	"github.com/ctaverna/repolapse/internal/source"
)

// arcadeHelp is what arcade says about itself.
var arcadeHelp = helpText{
	usage: "arcade [options] REPO",
	intro: "REPO is a folder, an https:// address or a history file. arcade makes a web page that replays the history\n" +
		"as a pixel-art mine, in two views: by authors and by sediments. The page is written in the current\n" +
		"folder as " + arcadeFile + ", in place of the one of the run before, or where -o says, and opened in the\n" +
		"default browser. With -o FILE.png, FILE.mp4 or FILE.gif it saves a picture, a video or an animated image\n" +
		"of the show instead, drawn by Google Chrome, Chromium or Microsoft Edge, which must be installed: it runs\n" +
		"with no window and with a profile of its own, and nothing is downloaded. An .mp4 needs ffmpeg as well, and a .gif does not.",
	outro: "The page and the pictures hold the names of authors and files and the subjects of commits as they are in\n" +
		"the history, and the page works from disk with no network. To publish one without them, write the history\n" +
		"with \"repolapse export --anonymize\" and use that file.\n" +
		"A file is the same on one machine with one version of the browser; between machines its pixels may differ.",
	more: "Run \"repolapse help\" for the commands, or \"repolapse arcade -h\" for the options.",
}

// runArcade makes the page of a history and opens it.
func runArcade(args []string, stdout, stderr io.Writer) int {
	return arcadeWith(interrupts, args, stdout, stderr)
}

// arcadeWith is runArcade with the way to make the context that Ctrl+C ends.
func arcadeWith(newContext func() (context.Context, context.CancelFunc), args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("repolapse arcade", stderr)
	fs.applies = arcadeApplies
	since, until := dateFlags(fs)
	compileFilter := filterFlags(fs)
	style := fs.String("style", arcade.StyleAuthors, "the view that is shown first: authors or sediments (both are in the page)")
	duration := fs.String("duration", "auto", "length of the show at speed 1x in `seconds`, from 10 to 600, or auto to take it from the history")
	highlight := fs.String("highlight", "", "keep the author called `NAME` in colour and turn the others grey, in both views\n(whole name, any case, as in the history)")
	hud := fs.String("hud", "all", "the panels the page draws at the start, which its settings can turn on and off: all, none, or a list of "+strings.Join(arcade.PanelNames, ", "))
	scenery := fs.String("scenery", "all", "what the page draws besides the data at the start: all, none, or a list of "+strings.Join(arcade.SceneryNames, ", "))
	fs.in(groupDrawn, "style", "duration", "highlight", "hud", "scenery")
	outPath := fs.String("o", "", "write to this `file`: the page, if it ends in .html or .htm; a picture of the end of\n"+
		"the show, if it ends in .png ("+arcadePNG.describe()+"); the whole show, if it ends in .mp4 ("+arcadeMP4.describe()+") or .gif\n"+
		"("+arcadeGIF.describe()+"; with --duration auto at most "+strconv.FormatFloat(arcadeGIF.autoSeconds, 'f', -1, 64)+" seconds of history, about 20 to 23\n"+
		"with the title and the end)")
	noOpen := fs.Bool("no-open", false, "write the page and do not open it in the browser (a picture or a video is never opened)")
	at := fs.String("at", "", "save the view when the show reaches the interval that holds this `date` (YYYY-MM-DD, in UTC), with people at work\n"+
		"and words in the air, instead of the end of the show: before the first commit it is the first interval. The picture shows\n"+
		"the date at the start of that interval, so 2015-06-01 may read May 2015")
	browserPath := fs.String("browser", "", "the `file` of the Google Chrome, Chromium or Microsoft Edge to draw with, or its name in the PATH, instead\nof the first one that is found (Chrome, then Chromium, then Edge)")
	fs.in(groupSaved, "o", "no-open", "at", "browser")
	cloneTimeout := cloneFlag(fs)

	rest, status, done := fs.parse(args, arcadeHelp, stdout, stderr)
	if done {
		return status
	}
	if len(rest) != 1 {
		arcadeHelp.mistake(stderr)
		return 2
	}
	fail := func(format string, a ...any) int {
		printf(stderr, "repolapse: "+format+"\n", a...)
		return 2
	}
	view := strings.ToLower(strings.TrimSpace(*style))
	switch view {
	case arcade.StyleAuthors, arcade.StyleSediments:
	case "skyline", "treemap", "petri":
		return fail("--style %s is a style of the terminal: repolapse terminal --style %s draws it; here the views are authors and sediments", view, view)
	default:
		return fail("unknown style %q: use authors or sediments", truncateText(*style, 40))
	}
	length, err := arcade.ParseLength(*duration)
	if err != nil {
		return fail("%v", err)
	}
	hidden, err := arcade.ParseParts(*hud, *scenery)
	if err != nil {
		return fail("%v", err)
	}
	toFile := fs.given("o")
	kind := arcadeHere
	var format arcadeFormat
	path := arcadeFile
	if toFile {
		path = *outPath
		if kind, format, err = arcadeOutput(*outPath); err != nil {
			return fail("%v", err)
		}
	}
	if err := fs.checkApplies(kind); err != nil {
		return fail("%v", err)
	}
	if fs.given("at") {
		if _, err := time.Parse("2006-01-02", *at); err != nil {
			return fail("--at must be a date like 2024-03-29, not %q", truncateText(*at, 40))
		}
	}
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}
	opts := source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter}
	req := pageRequest{repo: rest[0], path: path, toFile: toFile, noOpen: *noOpen, view: view, length: length, highlight: *highlight, hidden: hidden, source: opts, at: *at}

	ctx, stop := newContext()
	defer stop()
	if kind == arcadePicture || kind == arcadeMovie {
		// The browser, and then ffmpeg, are looked for before anything is made or read.
		if req.browser, err = lookForBrowser(*browserPath); err != nil {
			return browserMissing(stderr, err, format.what)
		}
		if format.video {
			if req.ffmpeg, err = mp4.Find(ctx); err != nil {
				if ctx.Err() != nil {
					printf(stderr, "repolapse: interrupted\n")
					return exitInterrupted
				}
				return ffmpegMissingWith(stderr, err, runtime.GOOS, "A file that ends in .gif needs no ffmpeg: repolapse writes it by itself.")
			}
		}
		req.format = format
		return saveArcade(ctx, req, stderr)
	}
	return makePage(ctx, req, stderr)
}

// The outputs of arcade: what a set of options can be used with.
const (
	arcadeHere    = 1 << iota // no -o: the page is arcadeFile
	arcadePage                // -o FILE.html or FILE.htm
	arcadeMovie               // -o FILE.mp4 or FILE.gif
	arcadePicture             // -o FILE.png
)

// arcadeApplies are the rules of arcade: the options that work only with some outputs.
var arcadeApplies = []applyRule{
	{"no-open", arcadeHere | arcadePage, "without -o or with -o FILE.html"},
	{"at", arcadePicture, "with -o FILE.png"},
	{"browser", arcadeMovie | arcadePicture, "with -o FILE.mp4, .gif or .png"},
}

// arcadeOutput says what -o asks for, by the extension of the file, in any case: the output, and for a file the
// format. Any other file, and -o -, are refused.
func arcadeOutput(path string) (int, arcadeFormat, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return arcadePage, arcadeFormat{}, nil
	case ".png":
		return arcadePicture, arcadePNG, nil
	case ".mp4":
		return arcadeMovie, arcadeMP4, nil
	case ".gif":
		return arcadeMovie, arcadeGIF, nil
	}
	return 0, arcadeFormat{}, fmt.Errorf("-o must be a file ending in .html, .htm, .mp4, .gif or .png, not %q", truncateText(path, 60))
}

// pageRequest is what is asked of arcade, after the options are checked.
type pageRequest struct {
	repo, path string
	// toFile is whether -o named the path, noOpen whether the page is only written.
	toFile, noOpen bool
	view           string
	length         arcade.Length
	highlight      string
	hidden         []string
	source         source.Options
	// at is the day of a picture, YYYY-MM-DD; empty is the end of the show.
	at string
	// browser is the program that draws a file, ffmpeg the one that writes an .mp4, and format what the extension chose.
	browser, ffmpeg string
	format          arcadeFormat
}

// makePage reads the history, builds the page, writes it, replacing what was there when the page is
// complete, and opens it in the browser. Ctrl+C leaves no partial file.
func makePage(ctx context.Context, req pageRequest, stderr io.Writer) int {
	interrupted := func() int {
		printf(stderr, "repolapse: interrupted\n")
		return exitInterrupted
	}
	// The file is made before the history is read, so that a place that cannot be written is known at once.
	var tmp *tempFile
	var err error
	if !req.toFile {
		err = checkReplaceable(req.path)
	}
	if err == nil {
		tmp, err = createTemp(req.path)
	}
	if err != nil {
		if !req.toFile {
			err = fmt.Errorf("%w; choose another file with -o FILE.html", err)
		}
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	defer tmp.discard()

	src, err := source.Open(ctx, req.repo, req.source)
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
	data, err := arcade.BuildWith(src.History, src.Meta.Name, arcade.Options{Length: req.length, Highlight: req.highlight, Hidden: req.hidden})
	if err != nil {
		return loadFailed(stderr, err)
	}
	if ctx.Err() != nil {
		return interrupted()
	}

	if err := arcade.WritePage(tmp.f, data, req.view); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	if ctx.Err() != nil {
		return interrupted()
	}
	if err := tmp.commit(); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	printf(stderr, "repolapse: wrote %s, %s\n", req.path, pageSize(req.path))
	if !req.toFile && history.NotIgnored(ctx, ".", arcadeFile) {
		printf(stderr, "repolapse: this folder is in a Git repository that does not ignore %s: take care not to commit it by mistake\n", arcadeFile)
	}
	if req.noOpen {
		return 0
	}
	// The browser is given the full path: it does not start in this folder.
	full, err := filepath.Abs(req.path)
	if err == nil {
		err = startBrowser(full)
	}
	if err != nil {
		printf(stderr, "repolapse: no browser could be started (%v); open the page by hand: %s\n", err, req.path)
	}
	return 0
}

// arcadeFile is the page that arcade writes, in the current folder, without -o. Each run replaces it.
const arcadeFile = "repolapse-arcade.html"

// checkReplaceable refuses to replace a file that is not a page of arcade: nobody named it, so it may be anything.
func checkReplaceable(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().IsRegular() {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		if arcade.IsPage(f) {
			return nil
		}
	}
	return fmt.Errorf("%s is already here and was not made by repolapse arcade", path)
}

// pageSize says how big a file is.
func pageSize(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "size unknown"
	}
	return humanSize(info.Size())
}
