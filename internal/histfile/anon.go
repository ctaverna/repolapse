package histfile

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

// AnonymizedName is the name given to the repository of an anonymized
// history, unless the caller picks another.
const AnonymizedName = "anonymized"

// Anonymize returns a copy of h in which author names, directory and file
// names, commit subjects and hashes are replaced by neutral labels. The shape
// of the history does not change: the same files are added, changed and
// deleted at the same moments, by the same authors.
//
// Labels keep the order of the names they replace, so that whatever the
// replay decides by comparing names it decides in the same way. The same
// input always gives the same labels. File extensions are not kept: the
// replay does not use them, and a name such as ".env" says too much.
func Anonymize(h *history.History) *history.History {
	paths := newPathLabels(h)
	out := &history.History{Repo: AnonymizedName}
	for _, p := range h.Initial {
		out.Initial = append(out.Initial, paths.of(p))
	}
	authors := authorLabels(h)
	out.Commits = make([]history.Commit, len(h.Commits))
	for i, c := range h.Commits {
		short := fmt.Sprintf("#%d", i+1)
		n := commitChanges(c.Changes, paths)
		out.Commits[i] = history.Commit{
			Hash: short, Short: short, Author: authors[c.Author],
			Date: c.Date, Hour: c.Hour, TZ: c.TZ, CTime: c.CTime,
			Changes: n,
		}
	}
	return out
}

func commitChanges(in []history.Change, paths *pathLabels) []history.Change {
	if len(in) == 0 {
		return nil
	}
	out := make([]history.Change, len(in))
	for i, ch := range in {
		out[i] = history.Change{Status: ch.Status, Path: paths.of(ch.Path)}
	}
	return out
}

// authorLabels maps each author to "Author N", N from 1 by number of
// commits, most first; equal counts keep the order of first appearance.
func authorLabels(h *history.History) map[string]string {
	counts := map[string]int{}
	var order []string
	for _, c := range h.Commits {
		if _, ok := counts[c.Author]; !ok {
			order = append(order, c.Author)
		}
		counts[c.Author]++
	}
	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	labels := make(map[string]string, len(order))
	for i, name := range order {
		labels[name] = fmt.Sprintf("Author %0*d", digits(len(order)), i+1)
	}
	return labels
}

// pathLabels replaces the parts of a path. A directory name and a file name
// are labelled apart, each in the order of the names it replaces.
type pathLabels struct {
	dirs, files map[string]string
	memo        map[string]string
}

func newPathLabels(h *history.History) *pathLabels {
	dirs, files := map[string]struct{}{}, map[string]struct{}{}
	add := func(p string) {
		parts := strings.Split(p, "/")
		for _, d := range parts[:len(parts)-1] {
			dirs[d] = struct{}{}
		}
		files[parts[len(parts)-1]] = struct{}{}
	}
	for _, p := range h.Initial {
		add(p)
	}
	for _, c := range h.Commits {
		for _, ch := range c.Changes {
			add(ch.Path)
		}
	}
	return &pathLabels{
		dirs:  rankLabels(dirs, "dir"),
		files: rankLabels(files, "file"),
		memo:  map[string]string{},
	}
}

// rankLabels gives the names, in sorted order, labels that sort the same way.
func rankLabels(names map[string]struct{}, prefix string) map[string]string {
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	w := digits(len(sorted))
	labels := make(map[string]string, len(sorted))
	for i, n := range sorted {
		labels[n] = fmt.Sprintf("%s-%0*d", prefix, w, i+1)
	}
	return labels
}

func (l *pathLabels) of(p string) string {
	if s, ok := l.memo[p]; ok {
		return s
	}
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if i < len(parts)-1 {
			parts[i] = l.dirs[part]
		} else {
			parts[i] = l.files[part]
		}
	}
	s := strings.Join(parts, "/")
	l.memo[p] = s
	return s
}

// digits is the number of decimal digits of n.
func digits(n int) int {
	d := 1
	for n >= 10 {
		n /= 10
		d++
	}
	return d
}
