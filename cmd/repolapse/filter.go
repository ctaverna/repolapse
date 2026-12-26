package main

import (
	"io"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

// patternList is a flag that can be given more than once.
type patternList []string

func (l *patternList) String() string { return strings.Join(*l, " ") }

func (l *patternList) Set(s string) error {
	*l = append(*l, s)
	return nil
}

// badFilter prints why a pattern was refused and returns the exit status.
func badFilter(stderr io.Writer, err error) int {
	printf(stderr, "repolapse: --%v\n", err)
	return 2
}

// reportFilter says how much of the history the filters kept, if there are any.
func reportFilter(stderr io.Writer, s *history.Stats) {
	if s != nil {
		printf(stderr, "filter: %d of %d commits, %d of %d files\n", s.Commits, s.AllCommits, s.Files, s.AllFiles)
	}
}
