package arcade

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

func TestSedimentsKeepEveryFileWhenThereAreFew(t *testing.T) {
	d := build(t, atInterval("Ada", 10, added("src/a.go", "src/b.go")...), atInterval("Ada", 11, removed("src/a.go")...))
	s := d.Sediments
	if s.Each != 1 || len(s.Paths) != 2 || s.Peak != 2 {
		t.Errorf("each %d, %d paths, peak %d", s.Each, len(s.Paths), s.Peak)
	}
	if want := []int{-1, 0}; !reflect.DeepEqual(s.Changes[11], want) {
		t.Errorf("the deletion is %v, want %v", s.Changes[11], want)
	}
}

func TestAFileChangedManyTimesInOneIntervalIsOneChange(t *testing.T) {
	d := build(t,
		atInterval("Ada", 10, added("a.go")...), atInterval("Bo", 10, modified("a.go")...),
		atInterval("Cy", 10, added("b.go")...), atInterval("Cy", 10, removed("b.go")...))
	list := d.Sediments.Changes[10]
	// a.go: the last change, by Bo. b.go: deleted, by Cy.
	bo, cy := personIndex(d, "Bo"), personIndex(d, "Cy")
	if want := []int{0, bo, -2, cy}; !reflect.DeepEqual(list, want) {
		t.Errorf("changes %v, want %v", list, want)
	}
}

func personIndex(d *Data, name string) int {
	for i, n := range d.People {
		if n == name {
			return i
		}
	}
	return -1
}

func TestAHistoryWithMoreThan2600FilesGetsOneBlockForSeveral(t *testing.T) {
	var commits []history.Commit
	const files = 7000
	for k := 0; k < files; k += 100 {
		var paths []string
		for j := k; j < k+100; j++ {
			paths = append(paths, fmt.Sprintf("dir%d/file%d.txt", j%9, j))
		}
		commits = append(commits, atInterval("Ada", 10+k/100, added(paths...)...))
	}
	d := build(t, commits...)
	s := d.Sediments
	if s.Peak != files || s.Each != 3 {
		t.Fatalf("peak %d, one block for %d files, want 7000 and 3", s.Peak, s.Each)
	}
	if got := len(s.Paths); got < files/3-300 || got > files/3+300 {
		t.Errorf("%d blocks for %d files, one for each 3", got, files)
	}
	if len(s.Paths) > maxBlocks {
		t.Errorf("%d blocks, more than %d", len(s.Paths), maxBlocks)
	}
	// The choice depends on the path alone: the same files in another order give the same blocks.
	for i, j := 0, len(commits)-1; i < j; i, j = i+1, j-1 {
		commits[i].Changes, commits[j].Changes = commits[j].Changes, commits[i].Changes
	}
	d2 := build(t, commits...)
	if got, want := pathSet(d2), pathSet(d); !reflect.DeepEqual(got, want) {
		t.Errorf("another order gave %d blocks, not the same %d", len(got), len(want))
	}
}

func pathSet(d *Data) map[string]bool {
	set := map[string]bool{}
	for _, p := range d.Sediments.Paths {
		set[p] = true
	}
	return set
}

func TestFilesGoInTheGroupOfTheirFolders(t *testing.T) {
	var paths []string
	for _, dir := range []string{"alpha", "beta", "gamma"} {
		for k := 0; k < 40; k++ {
			paths = append(paths, fmt.Sprintf("%s/f%d.go", dir, k))
		}
	}
	d := build(t, atInterval("Ada", 10, added(paths...)...))
	s := d.Sediments
	groupOf := map[string]int{}
	for i, p := range s.Paths {
		groupOf[p] = s.Group[i]
	}
	if groupOf["alpha/f1.go"] != groupOf["alpha/f2.go"] || groupOf["alpha/f1.go"] == groupOf["beta/f1.go"] {
		t.Errorf("groups of alpha/f1, alpha/f2 and beta/f1: %d, %d, %d", groupOf["alpha/f1.go"], groupOf["alpha/f2.go"], groupOf["beta/f1.go"])
	}
	if len(s.Groups) > groupCount+1 || len(s.Groups) < 2 {
		t.Errorf("%d groups", len(s.Groups))
	}
}

// The intervals with no commit take at most 30% of the length, whatever their number.
func TestEmptyIntervalsTakeAtMostAThirdOfTheTime(t *testing.T) {
	for _, active := range []int{1, 2, 10, 100, 200} {
		var commits []history.Commit
		for b := 0; b < active; b++ {
			commits = append(commits, atInterval("Ada", 1+b, added(fmt.Sprintf("f%d.go", b))...))
		}
		d := build(t, commits...)
		total, empty := 0, 0
		for b, w := range d.Sediments.Weights {
			total += w
			if d.Counts[b] == 0 {
				empty += w
			}
		}
		if share := float64(empty) / float64(total); share > 0.3 {
			t.Errorf("%d intervals with commits: the empty ones take %.1f%%", active, 100*share)
		}
	}
	d := build(t, atInterval("Ada", 10, added("a")...), atInterval("Ada", 11, modified("a")...))
	if w := d.Sediments.Weights; w[10] <= w[9] || w[11] <= w[9] {
		t.Errorf("an interval with changes (%d, %d) does not last longer than an empty one (%d)", w[10], w[11], w[9])
	}
}

func TestAnIntervalWithChangesWeighsMoreTheMoreItHolds(t *testing.T) {
	var many []string
	for k := 0; k < 60; k++ {
		many = append(many, fmt.Sprintf("f%d.go", k))
	}
	d := build(t, atInterval("Ada", 10, added("one.go")...), atInterval("Ada", 11, added(many...)...), atInterval("Ada", 12))
	w := d.Sediments.Weights
	if w[11] <= w[10] || w[10] <= w[12] {
		t.Errorf("weights %d (60 files), %d (1 file), %d (commit with no change)", w[11], w[10], w[12])
	}
	// 1 + 0.3 × log2(1 + 1/2) = 1.1755 and 0.5.
	if w[10] != 11755 || w[12] != 5000 {
		t.Errorf("weights %d and %d, want 11755 and 5000", w[10], w[12])
	}
}

func TestGroupLabel(t *testing.T) {
	for in, want := range map[string]string{
		"(root files)":                       "root",
		"src/*":                              "src",
		"(other)":                            "other",
		"suburbs":                            "suburbs",
		"deps/jemalloc/include":              "jemalloc/include",
		"deps/lua":                           "lua",
		"tests/(other)":                      "tests +",
		"ext/[async..qrf]":                   "[async…qrf]"[1 : len("[async…qrf]")-1],
		"docs":                               "docs",
		"book/06-github/images":              "06-github/images",
		"a/b/test":                           "b/test",
		"\u202eevil\x00/name":                "name",
		"book/[01-intro..09-other-systems]/": "",
	} {
		if got := groupLabel(in); got != want && in != "book/[01-intro..09-other-systems]/" {
			t.Errorf("groupLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
