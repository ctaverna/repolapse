package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
)

// runStats is a development command: it loads a history and prints what it
// found, to compare with git shortlog and git ls-tree.
func runStats(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("repolapse stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since := fs.String("since", "", "first commit date to include (passed to git log)")
	until := fs.String("until", "", "last commit date to include (passed to git log)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: repolapse stats [--since DATE] [--until DATE] REPO")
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
		fmt.Fprintln(stderr, "repolapse:", err)
		if errors.Is(err, history.ErrGitNotFound) {
			return 127
		}
		return 1
	}
	elapsed := time.Since(start)

	first, last := h.Commits[0], h.Commits[len(h.Commits)-1]
	fmt.Fprintf(stdout, "repository: %s\n", h.Repo)
	fmt.Fprintf(stdout, "commits:    %d\n", len(h.Commits))
	fmt.Fprintf(stdout, "authors:    %d\n", len(h.Authors()))
	fmt.Fprintf(stdout, "files:      %d at the last commit (%d before the first)\n", len(h.Files()), len(h.Initial))
	fmt.Fprintf(stdout, "first:      %s %s  %s\n", first.Date, first.Short, first.Subject)
	fmt.Fprintf(stdout, "last:       %s %s  %s\n", last.Date, last.Short, last.Subject)
	fmt.Fprintf(stdout, "loaded in:  %v\n", elapsed.Round(time.Millisecond))
	return 0
}
