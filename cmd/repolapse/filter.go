package main

import (
	"flag"
	"io"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/pathfilter"
)

// patternList is a flag that can be given more than once.
type patternList []string

func (l *patternList) String() string { return strings.Join(*l, " ") }

func (l *patternList) Set(s string) error {
	*l = append(*l, s)
	return nil
}

// filterFlags adds --only and --exclude. The function it returns, called
// after the flags are parsed, compiles them: nil when none was given.
func filterFlags(fs *flag.FlagSet) func() (*pathfilter.Filter, error) {
	var only, exclude patternList
	fs.Var(&only, "only", "keep only the files that match this `pattern`; can be given more than once"+
		"\nlike a line of .gitignore: vendor and *.pb.go match at any depth, src/gen from the root of the repository;"+
		"\n* ? [a-z] match inside a name, ** any number of folders, and a folder matches all that is in it")
	fs.Var(&exclude, "exclude", "leave out the files that match this `pattern`, even those of -only; can be given more than once")
	return func() (*pathfilter.Filter, error) { return pathfilter.Compile(only, exclude) }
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
