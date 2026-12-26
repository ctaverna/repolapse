package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/source"
)

// statsHelp is what stats says about itself.
var statsHelp = helpText{
	usage: "stats [options] REPO",
	intro: "REPO is a folder, an https:// address or a history file. stats prints the numbers of the history.",
	more:  "Run \"repolapse stats -h\" for the options.",
}

// runStats is a development command: it loads a history and prints what it
// found, to compare with git shortlog and git ls-tree.
func runStats(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("repolapse stats", stderr)
	since, until := dateFlags(fs)
	compileFilter := filterFlags(fs)
	cloneTimeout := cloneFlag(fs)
	rest, status, done := fs.parse(args, statsHelp, stdout, stderr)
	if done {
		return status
	}
	if len(rest) != 1 {
		statsHelp.mistake(stderr)
		return 2
	}
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}

	start := time.Now()
	src, err := source.Open(context.Background(), rest[0], source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter})
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	reportFilter(stderr, src.Filtered)
	h := src.History
	elapsed := time.Since(start)

	first, last := h.Commits[0], h.Commits[len(h.Commits)-1]
	printf(stdout, "repository: %s\n", skyline.Clean(h.Repo))
	printf(stdout, "commits:    %d\n", len(h.Commits))
	printf(stdout, "authors:    %d\n", len(h.Authors()))
	printf(stdout, "files:      %d at the last commit (%d before the first)\n", len(h.Files()), len(h.Initial))
	printf(stdout, "first:      %s %s  %s\n", first.Date, first.Short, skyline.Clean(first.Subject))
	printf(stdout, "last:       %s %s  %s\n", last.Date, last.Short, skyline.Clean(last.Subject))
	printf(stdout, "loaded in:  %v\n", elapsed.Round(time.Millisecond))
	return 0
}

// printf writes to a command's output. A failed write to a closed pipe is not
// something a command-line tool can usefully report.
func printf(w io.Writer, format string, a ...any) {
	_, _ = fmt.Fprintf(w, format, a...)
}
