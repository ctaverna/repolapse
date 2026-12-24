package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/pathfilter"
)

func filter(t *testing.T, only, exclude []string) *pathfilter.Filter {
	t.Helper()
	f, err := pathfilter.Compile(only, exclude)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func subjects(h *history.History) []string {
	var out []string
	for _, c := range h.Commits {
		out = append(out, c.Subject)
	}
	return out
}

func TestOpenWithAFilter(t *testing.T) {
	r := cityRepo(t)
	file := filepath.Join(t.TempDir(), "h.json")
	whole, err := Open(context.Background(), r.Dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if whole.Filtered != nil {
		t.Errorf("Filtered is set without a filter")
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := histfile.Encode(f, whole.History, whole.Meta, false); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	for name, arg := range map[string]string{"directory": r.Dir, "file": file} {
		t.Run(name, func(t *testing.T) {
			src, err := Open(context.Background(), arg, Options{Filter: filter(t, []string{"src"}, []string{"m1"})})
			if err != nil {
				t.Fatal(err)
			}
			if got, want := subjects(src.History), []string{"module 0", "module 2", "remove"}; !slices.Equal(got, want) {
				t.Errorf("commits %q, want %q", got, want)
			}
			if want := (history.Stats{Commits: 3, AllCommits: 5, Files: 7, AllFiles: 12}); src.Filtered == nil || *src.Filtered != want {
				t.Errorf("stats %+v, want %+v", src.Filtered, want)
			}
			if _, err := Open(context.Background(), arg, Options{Filter: filter(t, []string{"nowhere"}, nil)}); !errors.Is(err, ErrNoFiles) {
				t.Errorf("no file: %v", err)
			}
		})
	}
}

// The window is cut first: what was there before it is filtered as well.
func TestOpenWithAFilterAndAWindow(t *testing.T) {
	r := cityRepo(t)
	since := history.Options{Since: "2001-01-02T06:00:00+00:00"} // from "module 2"
	src, err := Open(context.Background(), r.Dir, Options{Options: since, Filter: filter(t, []string{"src/m0"}, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := subjects(src.History), []string{"remove"}; !slices.Equal(got, want) {
		t.Errorf("commits %q, want %q", got, want)
	}
	if got := src.History.Initial; len(got) != 4 || len(src.History.Files()) != 3 {
		t.Errorf("%d files before the window, %d at the end; want 4 and 3", len(got), len(src.History.Files()))
	}
	_, err = Open(context.Background(), r.Dir, Options{Options: since, Filter: filter(t, []string{"src/m1"}, nil)})
	if !errors.Is(err, history.ErrNoSelectedChanges) {
		t.Errorf("files that no commit touches: %v", err)
	}
}

func TestCloneWithAFilter(t *testing.T) {
	url := serve(t, cityRepo(t))
	tmp := ownTempDir(t)
	src, err := Open(context.Background(), url, Options{Filter: filter(t, []string{"doc"}, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := subjects(src.History), []string{"docs"}; !slices.Equal(got, want) {
		t.Errorf("commits %q, want %q", got, want)
	}
	if err := src.Close(); err != nil {
		t.Error(err)
	}
	if _, err := Open(context.Background(), url, Options{Filter: filter(t, []string{"nowhere"}, nil)}); !errors.Is(err, ErrNoFiles) {
		t.Errorf("no file: %v", err)
	}
	empty(t, tmp)
}
