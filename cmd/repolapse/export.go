package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/source"
)

// exportHelp is what export says about itself.
var exportHelp = helpText{
	usage: "export [options] REPO",
	intro: "REPO is a folder, an https:// address or a history file. export writes the history as JSON, to\n" +
		"play or draw later with any command.",
	outro: "The file holds author names, file paths and commit subjects as they are in the history;\n" +
		"--anonymize replaces them by labels.",
	more: "Run \"repolapse export -h\" for the options.",
}

// runExport writes a history as a JSON file.
func runExport(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("repolapse export", stderr)
	since, until := dateFlags(fs)
	compileFilter := filterFlags(fs)
	outPath := fs.String("o", "-", "write to this `file` (ending in .gz to compress), or to the standard output (default -)")
	anonymize := fs.Bool("anonymize", false, "replace author names, file names and commit subjects by labels")
	name := fs.String("name", "", "`name` of the repository in the file (default: the name of the folder, or \"anonymized\")")
	maxCommits := fs.Int("max-commits", 0, "stop with an error when the history has more `commits` (0 for no limit)")
	fs.in(groupSaved, "o", "anonymize", "name")
	fs.in(groupPart, "max-commits")
	cloneTimeout := cloneFlag(fs)
	rest, status, done := fs.parse(args, exportHelp, stdout, stderr)
	if done {
		return status
	}
	if len(rest) != 1 {
		exportHelp.mistake(stderr)
		return 2
	}
	if *maxCommits < 0 {
		printf(stderr, "repolapse: --max-commits must not be negative\n")
		return 2
	}
	filter, err := compileFilter()
	if err != nil {
		return badFilter(stderr, err)
	}

	src, err := source.Open(context.Background(), rest[0], source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout, Filter: filter})
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	reportFilter(stderr, src.Filtered)
	h := src.History
	if *maxCommits > 0 && len(h.Commits) > *maxCommits {
		printf(stderr, "repolapse: the history has %d commits, more than --max-commits %d\n", len(h.Commits), *maxCommits)
		return 1
	}

	meta := src.Meta
	if *anonymize {
		h = histfile.Anonymize(h)
		meta = histfile.Meta{Name: histfile.AnonymizedName, Anonymized: true}
	} else if !meta.Anonymized {
		printf(stderr, "repolapse: the file holds author names, file paths and commit subjects as they are; see --anonymize\n")
	}
	if *name != "" {
		meta.Name = *name
	}

	size, err := writeHistory(*outPath, stdout, h, meta)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 1
	}
	printf(stderr, "repolapse: exported %d commits, %d authors, %d files (%s)\n",
		len(h.Commits), len(h.Authors()), len(h.Files()), humanSize(size))
	return 0
}

// writeHistory writes the file and returns its size. A file that could not be
// written completely is removed.
func writeHistory(path string, stdout io.Writer, h *history.History, m histfile.Meta) (int64, error) {
	if path == "" || path == "-" {
		cw := &countWriter{w: stdout}
		err := histfile.Encode(cw, h, m, false)
		return cw.n, err
	}
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	cw := &countWriter{w: f}
	err = histfile.Encode(cw, h, m, strings.HasSuffix(strings.ToLower(path), ".gz"))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return 0, err
	}
	return cw.n, nil
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func humanSize(n int64) string {
	switch {
	case n >= 10<<20:
		return fmt.Sprintf("%d MB", n>>20)
	case n >= 10<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
