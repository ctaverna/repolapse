package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/source"
)

// runStats is a development command: it loads a history and prints what it
// found, to compare with git shortlog and git ls-tree.
func runStats(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("repolapse stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since, until := dateFlags(fs, "include")
	compileFilter := filterFlags(fs)
	cloneTimeout := fs.Duration("clone-timeout", source.DefaultCloneTimeout, "longest time to clone a repository given as a URL")
	fs.Usage = func() {
		printf(stderr, "usage: repolapse stats [options] REPO\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}

	start := time.Now()
	src, err := source.Open(context.Background(), fs.Arg(0), source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter})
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
