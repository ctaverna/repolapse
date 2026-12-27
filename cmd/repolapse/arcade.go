package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ctaverna/repolapse/internal/arcade"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/source"
)

// arcadeHelp is what arcade says about itself.
var arcadeHelp = helpText{
	usage: "arcade [options] REPO",
	intro: "REPO is a folder, an https:// address or a history file. arcade makes a web page that replays the history\n" +
		"as a pixel-art mine, in two views: by authors and by sediments. Without -o the page is written in a new\n" +
		"folder of the temporary folder of the system and opened in the default browser.",
	outro: "The page holds the names of authors and files and the subjects of commits as they are in the history, and\n" +
		"it works from disk with no network. To publish one without them, write the history with\n" +
		"\"repolapse export --anonymize\" and use that file.",
	more: "Run \"repolapse help\" for the commands, or \"repolapse arcade -h\" for the options.",
}

// runArcade makes the page of a history and opens it.
func runArcade(args []string, stdout, stderr io.Writer) int {
	return arcadeWith(interrupts, args, stdout, stderr)
}

// arcadeWith is runArcade with the way to make the context that Ctrl+C ends.
func arcadeWith(newContext func() (context.Context, context.CancelFunc), args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("repolapse arcade", stderr)
	since, until := dateFlags(fs)
	compileFilter := filterFlags(fs)
	style := fs.String("style", arcade.StyleAuthors, "the view that is shown first: authors or sediments (both are in the page)")
	duration := fs.String("duration", "auto", "length of the show at speed 1x in `seconds`, from 10 to 600, or auto to take it from the history")
	highlight := fs.String("highlight", "", "keep the author called `NAME` in colour and turn the others grey, in both views\n(whole name, any case, as in the history)")
	hud := fs.String("hud", "all", "the panels the page draws at the start, which its settings can turn on and off: all, none, or a list of "+strings.Join(arcade.PanelNames, ", "))
	scenery := fs.String("scenery", "all", "what the page draws besides the data at the start: all, none, or a list of "+strings.Join(arcade.SceneryNames, ", "))
	fs.in(groupDrawn, "style", "duration", "highlight", "hud", "scenery")
	outPath := fs.String("o", "", "write the page to this `file`, which ends in .html or .htm, and do not open it")
	fs.in(groupSaved, "o")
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
	if toFile {
		if err := checkPagePath(*outPath); err != nil {
			return fail("%v", err)
		}
	}
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}
	opts := source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter}

	ctx, stop := newContext()
	defer stop()
	return makePage(ctx, pageRequest{repo: rest[0], path: *outPath, toFile: toFile, view: view, length: length, highlight: *highlight, hidden: hidden, source: opts}, stderr)
}

// checkPagePath refuses a file that is not a page: -o ends in .html or .htm, in any case. A
// video, a GIF and a picture are made by the terminal command.
func checkPagePath(path string) error {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".html", ".htm":
		return nil
	case ".mp4", ".gif", ".png":
		return fmt.Errorf("-o %s: arcade writes a page, which ends in .html or .htm; repolapse terminal writes %s files", truncateText(path, 60), ext)
	}
	return fmt.Errorf("-o must be a file ending in .html or .htm, not %q", truncateText(path, 60))
}

// pageRequest is what is asked of arcade, after the options are checked.
type pageRequest struct {
	repo, path string
	toFile     bool
	view       string
	length     arcade.Length
	highlight  string
	hidden     []string
	source     source.Options
}

// makePage reads the history, builds the page, and writes it: to the file asked for, replacing
// what was there when the page is complete, or to a new private folder, where the browser opens
// it from. Ctrl+C leaves no partial file.
func makePage(ctx context.Context, req pageRequest, stderr io.Writer) int {
	interrupted := func() int {
		printf(stderr, "repolapse: interrupted\n")
		return exitInterrupted
	}
	var tmp *tempFile
	if req.toFile {
		// The file is made before the history is read, so that a place that cannot be written is known at once.
		var err error
		if tmp, err = createTemp(req.path); err != nil {
			printf(stderr, "repolapse: %v\n", err)
			return 1
		}
		defer tmp.discard()
	}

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

	if req.toFile {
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
		return 0
	}

	path, err := writeTemporaryPage(data, req.view)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	printf(stderr, "repolapse: wrote %s\n", path)
	if err := startBrowser(path); err != nil {
		printf(stderr, "repolapse: no browser could be started (%v); open the page by hand: %s\n", err, path)
	}
	return 0
}

// writeTemporaryPage writes the page in a new folder that only the user can read, in the temporary
// folder of the system. The folder stays: the browser reads the page after the program ends.
func writeTemporaryPage(data *arcade.Data, view string) (string, error) {
	dir, err := os.MkdirTemp("", "repolapse-arcade-")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	path := filepath.Join(dir, "index.html")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	err = arcade.WritePage(f, data, view)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return path, nil
}

// pageSize says how big a file is.
func pageSize(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "size unknown"
	}
	return humanSize(info.Size())
}
