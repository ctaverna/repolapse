package history

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/pathfilter"
)

// synthetic is a history written as "A path, M path, D path" for each commit.
func synthetic(initial []string, commits ...string) *History {
	h := &History{Repo: "r", Initial: initial}
	for i, s := range commits {
		c := Commit{Short: string(rune('a' + i)), Author: "Ada"}
		for _, f := range strings.Split(s, ", ") {
			if f != "" {
				c.Changes = append(c.Changes, Change{Status: f[0], Path: f[2:]})
			}
		}
		h.Commits = append(h.Commits, c)
	}
	return h
}

// text writes the commits of a history as synthetic takes them, after their names.
func text(h *History) []string {
	var out []string
	for _, c := range h.Commits {
		out = append(out, c.Short+": "+strings.Join(changes(c), ", "))
	}
	return out
}

func selector(t testing.TB, only, exclude []string) func(string) bool {
	t.Helper()
	f, err := pathfilter.Compile(only, exclude)
	if err != nil {
		t.Fatal(err)
	}
	return f.Selected
}

func TestFilter(t *testing.T) {
	build := func() *History {
		return synthetic([]string{"src/old.go", "vendor/old.go", "doc/old.md"},
			"A src/a.go, A vendor/v.go",
			"A vendor/w.go",
			"",
			"M src/a.go, A src/gen/g.go, D doc/old.md",
			"D src/old.go, D vendor/v.go",
		)
	}
	for _, tc := range []struct {
		name          string
		only, exclude []string
		initial, want []string
		stats         Stats
	}{
		{"everything, but for the empty commit", nil, nil,
			[]string{"src/old.go", "vendor/old.go", "doc/old.md"},
			[]string{"a: A src/a.go, A vendor/v.go", "b: A vendor/w.go",
				"d: M src/a.go, A src/gen/g.go, D doc/old.md", "e: D src/old.go, D vendor/v.go"},
			Stats{4, 5, 4, 4}},
		{"only a folder", []string{"src"}, nil,
			[]string{"src/old.go"},
			[]string{"a: A src/a.go", "d: M src/a.go, A src/gen/g.go", "e: D src/old.go"},
			Stats{3, 5, 2, 4}},
		{"a folder left out", nil, []string{"vendor"},
			[]string{"src/old.go", "doc/old.md"},
			[]string{"a: A src/a.go", "d: M src/a.go, A src/gen/g.go, D doc/old.md", "e: D src/old.go"},
			Stats{3, 5, 2, 4}},
		{"both", []string{"src"}, []string{"gen"},
			[]string{"src/old.go"},
			[]string{"a: A src/a.go", "d: M src/a.go", "e: D src/old.go"},
			Stats{3, 5, 1, 4}},
		{"a file deleted since", []string{"doc"}, nil,
			[]string{"doc/old.md"},
			[]string{"d: D doc/old.md"},
			Stats{1, 5, 0, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := build()
			got, stats, err := Filter(h, selector(t, tc.only, tc.exclude))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Initial, tc.initial) {
				t.Errorf("initial files %q, want %q", got.Initial, tc.initial)
			}
			if !reflect.DeepEqual(text(got), tc.want) {
				t.Errorf("commits %q, want %q", text(got), tc.want)
			}
			if stats != tc.stats {
				t.Errorf("stats %+v, want %+v", stats, tc.stats)
			}
			if len(got.Files()) != stats.Files || len(h.Files()) != stats.AllFiles {
				t.Errorf("stats %+v, but the files are %d of %d", stats, len(got.Files()), len(h.Files()))
			}
			// The result has slices of its own.
			for i := range got.Commits {
				for k := range got.Commits[i].Changes {
					got.Commits[i].Changes[k].Path = "changed"
				}
			}
			if !reflect.DeepEqual(h, build()) {
				t.Errorf("the input was changed")
			}
		})
	}
}

func TestFilterErrors(t *testing.T) {
	h := synthetic([]string{"src/a.go"}, "A doc/b.md", "")
	if _, _, err := Filter(h, selector(t, []string{"nowhere"}, nil)); !errors.Is(err, ErrNoFiles) {
		t.Errorf("nothing selected: %v", err)
	}
	if _, _, err := Filter(h, selector(t, []string{"src"}, nil)); !errors.Is(err, ErrNoSelectedChanges) {
		t.Errorf("no commit left: %v", err)
	}
}

func TestFilterAsksOncePerPath(t *testing.T) {
	asked := map[string]int{}
	h := synthetic([]string{"a"}, "M a, A b", "M b", "D a")
	if _, _, err := Filter(h, func(p string) bool { asked[p]++; return true }); err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"a": 1, "b": 1}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
}
