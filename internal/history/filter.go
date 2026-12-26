package history

import (
	"errors"
	"slices"
)

// Errors of Filter.
var (
	// ErrNoFiles is returned when no path of the history is selected.
	ErrNoFiles = errors.New("no file matches the filters")
	// ErrNoSelectedChanges is returned when the selected files were there
	// before the first commit and no commit touches them.
	ErrNoSelectedChanges = errors.New("no commit changes the files the filters keep")
)

// Stats says how much of a history a filter kept. Files are counted at the
// last commit.
type Stats struct {
	Commits, AllCommits int
	Files, AllFiles     int
}

// Filter returns the history of the selected paths alone. A commit left with
// no changes is dropped, and so is one that had none to begin with, as most
// merges: it says nothing about the selected paths.
//
// Changes are relative to the commit replayed before, so leaving some out
// never makes a later one wrong. h is not changed, and the result shares only
// strings with it. selected is called once for each path.
func Filter(h *History, selected func(path string) bool) (*History, Stats, error) {
	type state struct{ selected, present bool }
	var states []state
	index := make(map[string]int, len(h.Initial))
	apply := func(path string, present bool) bool {
		i, ok := index[path]
		if !ok {
			i = len(states)
			index[path] = i
			states = append(states, state{selected: selected(path)})
		}
		states[i].present = present
		return states[i].selected
	}

	out := &History{Repo: h.Repo}
	for _, p := range h.Initial {
		if apply(p, true) {
			out.Initial = append(out.Initial, p)
		}
	}
	var kept []Change // reused, so that each commit gets a slice of its size
	for i := range h.Commits {
		c := h.Commits[i]
		kept = kept[:0]
		for _, ch := range c.Changes {
			if apply(ch.Path, ch.Status != 'D') {
				kept = append(kept, ch)
			}
		}
		if len(kept) == 0 {
			continue
		}
		c.Changes = slices.Clone(kept)
		out.Commits = append(out.Commits, c)
	}

	stats := Stats{Commits: len(out.Commits), AllCommits: len(h.Commits)}
	matched := false
	for _, s := range states {
		matched = matched || s.selected
		if s.present {
			stats.AllFiles++
			if s.selected {
				stats.Files++
			}
		}
	}
	switch {
	case !matched:
		return nil, stats, ErrNoFiles
	case len(out.Commits) == 0:
		return nil, stats, ErrNoSelectedChanges
	}
	return out, stats, nil
}
