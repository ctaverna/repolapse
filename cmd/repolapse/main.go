// Command repolapse replays the history of a Git repository as an animation.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/ctaverna/repolapse/internal/history"
	tcolor "github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/plain"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene"
	"github.com/ctaverna/repolapse/internal/scene/territory"
	"github.com/ctaverna/repolapse/internal/source"
)

// version is overridden at build time, by the release build:
//
//	go build -ldflags "-X main.version=0.1.0" ./cmd/repolapse
//
// When it is not (a build from a clone, or go install), versionString asks
// the Go toolchain what it recorded.
var version = "dev"

const defaultFPS = 24

// versionString is the version to show: the one set at build time, or the
// module version that go install recorded (without the leading "v", to read
// the same as the release's), or "dev".
func versionString() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return version
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	return runWith(args, os.Stdout, os.Stderr)
}

func runWith(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "stats" {
		return runStats(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "export" {
		return runExport(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "record" {
		return runRecord(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "snapshot" {
		return runSnapshot(args[1:], stdout, stderr)
	}

	fs := flag.NewFlagSet("repolapse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	since, until := dateFlags(fs, "replay")
	compileFilter := filterFlags(fs)
	paceOpts := paceFlags(fs)
	fps := fs.Int("fps", defaultFPS, "frames per second")
	plainMode := fs.Bool("plain", false, "print the frames as text instead of drawing them (also when the output is not a terminal)")
	color := fs.String("color", "auto", "colours: auto, truecolor, 256, 16 or none")
	styleFlag, sceneryFlag, hudFlag, highlightFlag := lookFlags(fs)
	cloneTimeout := fs.Duration("clone-timeout", source.DefaultCloneTimeout, "longest time to clone a repository given as a URL")
	fs.Usage = func() {
		printf(stderr, "usage: repolapse [options] REPO\n")
		printf(stderr, "       repolapse COMMAND [options] SOURCE\n\n")
		printf(stderr, "REPO is a folder, an https:// address, or a history file.\n\n")
		printf(stderr, "commands (repolapse COMMAND -h shows the options of each):\n")
		printf(stderr, "  export    write the history of a repository to a file (JSON, or .gz)\n")
		printf(stderr, "  stats     print numbers about a history\n")
		printf(stderr, "  snapshot  print one frame, with colours\n")
		printf(stderr, "  record    write the replay to a GIF or an MP4 file\n\n")
		printf(stderr, "options of the replay:\n")
		fs.PrintDefaults()
	}
	rest, err := parseInterspersed(fs, args)
	if err != nil {
		return 2
	}
	if *showVersion {
		printf(stdout, "repolapse %s\n", versionString())
		return 0
	}
	if len(rest) != 1 {
		fs.Usage()
		return 2
	}
	if *fps < 1 {
		printf(stderr, "repolapse: --fps must be at least 1\n")
		return 2
	}
	pacing, err := paceOpts()
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	if !validDuration(pacing) {
		printf(stderr, "repolapse: --duration must be positive\n")
		return 2
	}

	if _, err := tcolor.ParseMode(*color, os.Getenv, false); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	look, err := replay.ParseLook(*styleFlag, *sceneryFlag, *hudFlag)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	look.Highlight = *highlightFlag
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}
	opts := source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter}
	if f, ok := stdout.(*os.File); ok && !*plainMode && isTerminal(stdout) {
		return runPlay(rest[0], opts, pacing, *fps, *color, look, f, stderr)
	}
	return runPlain(rest[0], opts, pacing, *fps, look, stdout, stderr)
}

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

// dateFormats says what --since and --until take.
const dateFormats = "\nany date git log takes: 2012-03-29, 2012-03-29T18:00:00, 2012-03-29T18:00:00+02:00, \"2 years ago\"" +
	"\n(git gives a date alone the time of day it is now: add T00:00:00 for the start of the day)"

// dateFlags adds --since and --until; verb is what is done with the commits
// ("replay", "include").
func dateFlags(fs *flag.FlagSet, verb string) (since, until *string) {
	since = fs.String("since", "", "first commit `date` to "+verb+dateFormats)
	until = fs.String("until", "", "last commit `date` to "+verb+" (see -since)")
	return since, until
}

// lookFlags adds the options that choose how the replay is drawn. Their
// default is empty: the default of the style.
func lookFlags(fs *flag.FlagSet) (style, scenery, hud, highlight *string) {
	style = fs.String("style", "", "how to show the history: "+strings.Join(replay.Styles, ", ")+" (default skyline)")
	usage := "what to draw besides the data: all, none, or a list of the style's own (default all):"
	for _, s := range replay.Styles {
		usage += fmt.Sprintf("\n  %-8s %s", s, strings.Join(replay.SceneryNames(s), ", "))
	}
	scenery = fs.String("scenery", "", usage)
	hud = fs.String("hud", "", "which panels to draw, for every style: all, none, or a list of "+strings.Join(scene.PanelNames, ", ")+" (default all but summary)")
	highlight = fs.String("highlight", "", "draw the author called `NAME` in their colour and the others in grey, for every style\n(whole name, any case, as in the history; has no visible effect with --color none)")
	return style, scenery, hud, highlight
}

// parseInterspersed parses flags that may come before, between or after the
// positional arguments, as in `repolapse REPO --until DATE`.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// isTerminal reports whether w is a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func isBrokenPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE)
}

// loadFailed prints why a history could not be read and returns the exit
// status for it.
func loadFailed(stderr io.Writer, err error) int {
	printf(stderr, "repolapse: %v\n", err)
	if errors.Is(err, history.ErrGitNotFound) {
		return 127
	}
	return 1
}
