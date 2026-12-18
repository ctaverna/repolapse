// Command repolapse replays the history of a Git repository as an animation.
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"math"
	"os"
	"runtime/debug"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/ctaverna/repolapse/internal/history"
	tcolor "github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/plain"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/source"
)

// version is overridden at build time, by the release build:
//
//	go build -ldflags "-X main.version=0.1.0" ./cmd/repolapse
//
// When it is not (a build from a clone, or go install), versionString asks
// the Go toolchain what it recorded.
var version = "dev"

const (
	defaultDuration = 60.0
	defaultFPS      = 24
)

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
	if len(args) > 0 && args[0] == "snapshot" {
		return runSnapshot(args[1:], stdout, stderr)
	}

	fs := flag.NewFlagSet("repolapse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	since := fs.String("since", "", "first commit date to replay (passed to git log)")
	until := fs.String("until", "", "last commit date to replay (passed to git log)")
	duration := fs.Float64("duration", defaultDuration, "length of the replay in `seconds`")
	fps := fs.Int("fps", defaultFPS, "frames per second")
	plainMode := fs.Bool("plain", false, "print the frames as text instead of drawing them (also when the output is not a terminal)")
	color := fs.String("color", "auto", "colours: auto, truecolor, 256, 16 or none")
	sceneryFlag := fs.String("scenery", "all", "what to draw besides the towers: all, none, or a list of trees, weather, traffic")
	hudFlag := fs.String("hud", "board,calendar,details", "which panels to draw: all, none, or a list of board, calendar, details, summary")
	cloneTimeout := fs.Duration("clone-timeout", source.DefaultCloneTimeout, "longest time to clone a repository given as a URL")
	fs.Usage = func() {
		printf(stderr, "usage: repolapse [options] REPO\n")
		printf(stderr, "       repolapse COMMAND [options] SOURCE\n\n")
		printf(stderr, "REPO is a folder, an https:// address, or a history file.\n\n")
		printf(stderr, "commands (repolapse COMMAND -h shows the options of each):\n")
		printf(stderr, "  export    write the history of a repository to a file (JSON, or .gz)\n")
		printf(stderr, "  stats     print numbers about a history\n")
		printf(stderr, "  snapshot  print one frame, with colours\n\n")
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
	if !(*duration > 0) || math.IsInf(*duration, 0) {
		printf(stderr, "repolapse: --duration must be positive\n")
		return 2
	}

	if _, err := tcolor.ParseMode(*color, os.Getenv, false); err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	scenery, err := skyline.ParseScenery(*sceneryFlag)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	hud, err := skyline.ParseHUD(*hudFlag)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	opts := source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout}
	if f, ok := stdout.(*os.File); ok && !*plainMode && isTerminal(stdout) {
		return runPlay(rest[0], opts, *duration, *fps, *color, scenery, hud, f, stderr)
	}
	return runPlain(rest[0], opts, *duration, *fps, stdout, stderr)
}

// runPlain loads a history and prints its frames as text.
func runPlain(repo string, opts source.Options, duration float64, fps int, stdout, stderr io.Writer) int {
	src, err := source.Open(context.Background(), repo, opts)
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	h := src.History
	frames := replay.FrameCount(duration, fps)
	c := replay.Build(h, "", frames, fps)
	if err := plain.Write(stdout, c, frames); err != nil {
		// A closed pipe (`| head`) is not worth a message.
		if !errors.Is(err, io.ErrClosedPipe) && !isBrokenPipe(err) {
			printf(stderr, "repolapse: %v\n", err)
		}
		return 1
	}
	return 0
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
