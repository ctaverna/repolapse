package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// runStats is a development command: it loads a history and prints what it
// found, to compare with git shortlog and git ls-tree.
func runStats(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("repolapse stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since := fs.String("since", "", "first commit date to include (passed to git log)")
	until := fs.String("until", "", "last commit date to include (passed to git log)")
	fs.Usage = func() {
		printf(stderr, "usage: repolapse stats [--since DATE] [--until DATE] REPO\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}

	start := time.Now()
	h, err := history.Load(context.Background(), fs.Arg(0), history.Options{Since: *since, Until: *until})
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		if errors.Is(err, history.ErrGitNotFound) {
			return 127
		}
		return 1
	}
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
