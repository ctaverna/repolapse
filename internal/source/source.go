// Package source turns what the user typed into a history: a local
// directory, or a history file written by `repolapse export`.
package source

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/pathfilter"
)

// Source is an opened history. Close it when done: it removes whatever was
// made on disk to read it.
type Source struct {
	History *history.History
	// Meta describes where the history comes from. Name is always set.
	Meta histfile.Meta
	// Filtered says what Options.Filter kept. It is nil without a filter.
	Filtered *history.Stats

	cleanup func() error
}

// Close removes temporary files. It is safe to call twice.
func (s *Source) Close() error {
	if s == nil || s.cleanup == nil {
		return nil
	}
	f := s.cleanup
	s.cleanup = nil
	return f()
}

// ErrWindowOnFile is returned when --since or --until is given for a history
// file, which already holds a fixed window.
var ErrWindowOnFile = errors.New("--since and --until do not apply to a history file")

// Options say which part of a history to read, and how to fetch it.
type Options struct {
	history.Options
	// CloneTimeout limits a clone of a URL. Zero means DefaultCloneTimeout.
	CloneTimeout time.Duration
	// Filter chooses the paths to keep. Nil keeps them all.
	Filter *pathfilter.Filter
}

// ErrNoFiles is returned when the filter keeps no path of the history.
var ErrNoFiles = history.ErrNoFiles

// Open reads the history named by arg: an https URL, a history file (a path
// ending in .json or .gz, or one that starts like JSON or gzip), or a
// directory. The filter, if any, is applied last, so everything that reads
// the Source sees only what it keeps.
func Open(ctx context.Context, arg string, o Options) (*Source, error) {
	s, err := open(ctx, arg, o)
	if err != nil || o.Filter == nil {
		return s, err
	}
	h, stats, err := history.Filter(s.History, o.Filter.Selected)
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	s.History, s.Filtered = h, &stats
	return s, nil
}

func open(ctx context.Context, arg string, o Options) (*Source, error) {
	if isURL(arg) {
		return openURL(ctx, arg, o)
	}
	if isHistoryFile(arg) {
		if o.Since != "" || o.Until != "" {
			return nil, ErrWindowOnFile
		}
		return openFile(arg)
	}
	if _, err := os.Stat(arg); err != nil && looksRemote(arg) {
		return nil, ErrOnlyHTTPS
	}
	h, err := history.Load(ctx, arg, o.Options)
	if err != nil {
		return nil, err
	}
	return &Source{History: h, Meta: histfile.Meta{Name: DirName(arg)}}, nil
}

func openFile(path string) (*Source, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	h, m, err := histfile.Decode(f, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if m.Name == "" {
		m.Name = fileName(path)
	}
	return &Source{History: h, Meta: m}, nil
}

// isHistoryFile tells whether arg is a regular file that looks like a history
// file. A directory is never one, whatever its name.
func isHistoryFile(arg string) bool {
	info, err := os.Stat(arg)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	switch strings.ToLower(filepath.Ext(arg)) {
	case ".json", ".gz":
		return true
	}
	f, err := os.Open(arg)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head, _ := bufio.NewReader(f).Peek(2)
	return len(head) > 0 && (head[0] == '{' || (len(head) == 2 && head[0] == 0x1f && head[1] == 0x8b))
}

// DirName is what the header calls a repository: the name of its folder.
func DirName(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if name := filepath.Base(abs); name != "" && name != "." && name != string(filepath.Separator) {
		return name
	}
	return path
}

// fileName is the name of a history file without .gz and .json.
func fileName(path string) string {
	name := filepath.Base(path)
	name = strings.TrimSuffix(name, ".gz")
	name = strings.TrimSuffix(name, ".json")
	if name == "" {
		return "history"
	}
	return name
}
