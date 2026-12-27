// Command repolapse replays the history of a Git repository as an animation.
package main

import (
	"errors"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/ctaverna/repolapse/internal/history"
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

// A command is one of the words that can come first on the command line.
type command struct {
	name    string
	summary string
	run     func(args []string, stdout, stderr io.Writer) int
}

// commands are the commands, in the order the help lists them. A first
// argument that is none of them, nor help, is the first of the arguments of
// terminal: repolapse REPO is repolapse terminal REPO.
var commands = []command{
	{"terminal", "play the history in the terminal, or save it with -o (the default command)", runTerminal},
	{"arcade", "make a web page that replays the history as a pixel-art mine", runArcade},
	{"export", "write the history to a file (JSON, or .gz)", runExport},
	{"stats", "print the numbers of a history", runStats},
}

func runWith(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "help":
			return runHelp(args[1:], stdout, stderr)
		case "-h", "-help", "--help":
			printGeneralHelp(stdout)
			return 0
		}
		for _, c := range commands {
			if c.name == args[0] {
				return c.run(args[1:], stdout, stderr)
			}
		}
	}
	return runTerminal(args, stdout, stderr)
}

// runHelp prints the general help, or the options of the command named.
func runHelp(args []string, stdout, stderr io.Writer) int {
	switch len(args) {
	case 0:
		printGeneralHelp(stdout)
		return 0
	case 1:
		if args[0] == "help" {
			printGeneralHelp(stdout)
			return 0
		}
		for _, c := range commands {
			if c.name == args[0] {
				return c.run([]string{"-h"}, stdout, stderr)
			}
		}
	}
	printf(stderr, "repolapse: no command called %s\nusage: repolapse help [COMMAND]\n", truncateText(strings.Join(args, " "), 40))
	return 2
}

// printGeneralHelp prints what fits in a screen: the commands, some examples
// and the way to the options.
func printGeneralHelp(w io.Writer) {
	printf(w, "repolapse replays the history of a Git repository.\n\n")
	printf(w, "usage: repolapse [terminal] [options] REPO\n")
	printf(w, "       repolapse COMMAND [options] REPO\n\n")
	printf(w, "commands:\n")
	for _, c := range commands {
		printf(w, "  %-9s %s\n", c.name, c.summary)
	}
	printf(w, "  %-9s %s\n\n", "help", "show this help, or the options of a command")
	printf(w, "examples:\n")
	printf(w, "  repolapse .                       play the history of this folder\n")
	printf(w, "  repolapse -o history.mp4 .        save it as a video (needs ffmpeg); .gif needs nothing\n")
	printf(w, "  repolapse -o end.png .            save the picture that stays at the end\n")
	printf(w, "  repolapse export -o h.json.gz URL write a history to a file\n\n")
	printf(w, "REPO is a folder, an https:// address or a history file. A folder with the name of a\n")
	printf(w, "command is given as a path (./terminal). repolapse COMMAND -h shows the options.\n")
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
