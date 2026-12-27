package plan

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

// synthetic builds a history in memory: commit i adds the files of batch i.
func synthetic(batches ...[]string) *history.History {
	h := &history.History{}
	for _, b := range batches {
		var c history.Commit
		for _, p := range b {
			c.Changes = append(c.Changes, history.Change{Status: 'A', Path: p})
		}
		h.Commits = append(h.Commits, c)
	}
	return h
}

func files(dir string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s/f%03d.go", dir, i)
	}
	return out
}

func concat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// bigTree is a repository of about 430 files with a clear structure.
func bigTree() *history.History {
	var all [][]string
	for i := 0; i < 10; i++ {
		all = append(all, files(fmt.Sprintf("src/mod%02d", i), 30))
	}
	all = append(all, files("doc", 40), files("test", 60))
	for i := 0; i < 8; i++ {
		all = append(all, files(fmt.Sprintf("lib/sub%d", i), 3))
	}
	all = append(all, []string{"README", "LICENSE", "Makefile", "go.mod", "main.go"})
	return synthetic(all...)
}

func allPaths(h *history.History) []string {
	var out []string
	for p := range h.Files() {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func TestAncestors(t *testing.T) {
	cases := map[string][]string{
		"f":       {""},
		"a/f":     {"", "a"},
		"a/b/c/f": {"", "a", "a/b", "a/b/c"},
	}
	for path, want := range cases {
		if got := ancestors(path); !reflect.DeepEqual(got, want) {
			t.Errorf("ancestors(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestBuildCountInRange(t *testing.T) {
	p := Build(bigTree(), 0)
	if n := p.Len(); n < MinBuildings || n > MaxBuildings {
		t.Errorf("%d buildings, want %d to %d: %q", n, MinBuildings, MaxBuildings, p.Names)
	}
	if len(p.Districts) != p.Len() || len(p.Labels) != p.Len() {
		t.Errorf("tables out of step: %d names, %d districts, %d labels",
			p.Len(), len(p.Districts), len(p.Labels))
	}
}

func TestBuildNamesAreUniqueAndSuburbsLast(t *testing.T) {
	p := Build(bigTree(), 0)
	seen := map[string]bool{}
	for i, n := range p.Names {
		if seen[n] {
			t.Errorf("duplicate building name %q", n)
		}
		seen[n] = true
		if n == "suburbs" && i != p.Len()-1 {
			t.Errorf("suburbs is building %d of %d, want the last", i, p.Len())
		}
	}
}

func TestEveryPathHasOneBuilding(t *testing.T) {
	h := bigTree()
	p := Build(h, 0)
	for _, path := range allPaths(h) {
		b := p.Lookup(path)
		if b < 0 || b >= p.Len() {
			t.Fatalf("Lookup(%q) = %d, out of range 0..%d", path, b, p.Len()-1)
		}
		if again := p.Lookup(path); again != b {
			t.Fatalf("Lookup(%q) is not stable: %d then %d", path, b, again)
		}
	}
	// A path the plan has never seen still gets a building.
	if b := p.Lookup("never/seen/before.txt"); b < 0 || b >= p.Len() {
		t.Errorf("unknown path got building %d", b)
	}
}

func TestPathsOfOneDirectoryShareABuilding(t *testing.T) {
	h := bigTree()
	p := Build(h, 0)
	byDir := map[string]int{}
	for _, path := range allPaths(h) {
		i := strings.LastIndexByte(path, '/')
		if i < 0 {
			continue
		}
		dir := path[:i]
		b := p.Lookup(path)
		if prev, ok := byDir[dir]; ok && prev != b {
			t.Errorf("files of %q are split between buildings %q and %q", dir, p.Names[prev], p.Names[b])
		}
		byDir[dir] = b
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	h := bigTree()
	first := Build(h, 0)
	for i := 0; i < 20; i++ {
		again := Build(h, 0)
		if !reflect.DeepEqual(first.Names, again.Names) {
			t.Fatalf("run %d: names differ\n got %q\nwant %q", i, again.Names, first.Names)
		}
		if !reflect.DeepEqual(first.Districts, again.Districts) {
			t.Fatalf("run %d: districts differ", i)
		}
	}
}

func TestBriefDirectoryGetsNoBuilding(t *testing.T) {
	// 800 commits, so peaks are sampled every second commit. A directory with
	// 500 files that exists only between two samples is never seen.
	var batches [][]string
	for i := 0; i < 20; i++ {
		batches = append(batches, files(fmt.Sprintf("real/d%02d", i), 20))
	}
	h := synthetic(batches...)
	for len(h.Commits) < 800 {
		h.Commits = append(h.Commits, history.Commit{})
	}
	// Commit 800-2 adds the burst, commit 800-1 removes it again: both fall
	// in the same sampling window.
	burst := files("zoneinfo", 500)
	add, del := &h.Commits[len(h.Commits)-2], &h.Commits[len(h.Commits)-1]
	for _, p := range burst {
		add.Changes = append(add.Changes, history.Change{Status: 'A', Path: p})
		del.Changes = append(del.Changes, history.Change{Status: 'D', Path: p})
	}
	p := Build(h, 0)
	for _, n := range p.Names {
		if strings.Contains(n, "zoneinfo") {
			t.Errorf("a directory that lived for one sample got a building: %q", p.Names)
		}
	}
}

func TestSplitMakesChildrenAndSelf(t *testing.T) {
	var all [][]string
	for i := 0; i < 4; i++ {
		all = append(all, files(fmt.Sprintf("big/c%d", i), 60))
	}
	all = append(all, concat(files("big", 100), files("other", 50)))
	p := Build(synthetic(all...), 6)
	has := func(name string) bool {
		for _, n := range p.Names {
			if n == name {
				return true
			}
		}
		return false
	}
	if !has("big/c0") {
		t.Errorf("want a building for big/c0, got %q", p.Names)
	}
	if !has("big/*") {
		t.Errorf("want a building for the files directly in big, got %q", p.Names)
	}
	if b := p.Lookup("big/f001.go"); p.Names[b] != "big/*" {
		t.Errorf("a file directly in big is in %q, want big/*", p.Names[b])
	}
	if b := p.Lookup("big/c2/f005.go"); p.Names[b] != "big/c2" {
		t.Errorf("big/c2/f005.go is in %q, want big/c2", p.Names[b])
	}
}

func TestSmallSiblingsAreGrouped(t *testing.T) {
	var all [][]string
	for i := 0; i < 6; i++ {
		all = append(all, files(fmt.Sprintf("heavy%d", i), 80))
	}
	for i := 0; i < 8; i++ {
		all = append(all, files(fmt.Sprintf("lib/s%d", i), 8))
	}
	// At threshold 50, lib (64 files) is split into eight children of 8,
	// each lighter than 30% of the threshold, so they are grouped: six in
	// the first group (48 files), two in the second (16).
	p := finish(measure(synthetic(all...)).attempt(50))

	want := map[string]string{
		"lib/s0/f001.go": "lib/[s0..s5]",
		"lib/s5/f001.go": "lib/[s0..s5]",
		"lib/s6/f001.go": "lib/[s6..s7]",
		"lib/s7/f001.go": "lib/[s6..s7]",
		"heavy3/f001.go": "heavy3",
	}
	for path, name := range want {
		if got := p.Names[p.Lookup(path)]; got != name {
			t.Errorf("%s is in %q, want %q (buildings: %q)", path, got, name, p.Names)
		}
	}
	b := p.Lookup("lib/s3/f001.go")
	if m := p.Member("lib/s3/f001.go", b); m != "s3" {
		t.Errorf("Member = %q, want s3", m)
	}
	if m := p.Member("heavy0/f001.go", p.Lookup("heavy0/f001.go")); m != "" {
		t.Errorf("Member of a plain building = %q, want empty", m)
	}
}

func TestSingleFileHistory(t *testing.T) {
	h := synthetic([]string{"main.go"})
	p := Build(h, 0)
	if p.Len() != 1 {
		t.Fatalf("%d buildings, want 1: %q", p.Len(), p.Names)
	}
	if b := p.Lookup("main.go"); b != 0 {
		t.Errorf("Lookup = %d, want 0", b)
	}
}

func TestInitialFilesCount(t *testing.T) {
	h := &history.History{Initial: concat(files("a", 100), files("b", 100), files("c", 100))}
	h.Commits = []history.Commit{{}}
	p := Build(h, 3)
	if p.Lookup("a/f001.go") == p.Lookup("b/f001.go") {
		t.Errorf("a and b share a building: %q", p.Names)
	}
}

func TestDistrictAndLabel(t *testing.T) {
	cases := []struct {
		m        meta
		district string
		label    string
	}{
		{meta{kindSuburbs, ""}, "suburbs", "suburbs"},
		{meta{kindTree, "src/cmd"}, "src", "cmd"},
		{meta{kindTree, "doc"}, "doc", "doc"},
		{meta{kindTree, ""}, "", "/"},
		{meta{kindSelf, "src/pkg"}, "src", "pkg"},
		{meta{kindSelf, ""}, "/", "/"},
		{meta{kindGroup, "src/pkg"}, "src/pkg", "pkg"},
		{meta{kindGroup, ""}, "misc", "misc"},
		{meta{kindMisc, ""}, "misc", "misc"},
	}
	for _, c := range cases {
		if got := districtOf(c.m); got != c.district {
			t.Errorf("districtOf(%+v) = %q, want %q", c.m, got, c.district)
		}
		if got := staticLabel(c.m); got != c.label {
			t.Errorf("staticLabel(%+v) = %q, want %q", c.m, got, c.label)
		}
	}
}

// TestBuildFromRealRepository goes through history.Load, to prove that the
// plan accepts what the loader produces.
func TestBuildFromRealRepository(t *testing.T) {
	r := testrepo.New(t)
	for i := 0; i < 5; i++ {
		for j := 0; j < 10; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Write("README.md", "hello")
	r.Commit("readme")
	r.Remove("src/m0/f0.go")
	r.Commit("remove one")

	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := Build(h, 0)
	if p.Len() == 0 {
		t.Fatal("no buildings")
	}
	for path := range h.Files() {
		if b := p.Lookup(path); b < 0 || b >= p.Len() {
			t.Errorf("Lookup(%q) = %d, out of range", path, b)
		}
	}
}

// TestGoRepository runs the plan on a real clone of golang/go, up to Go 1.0.
// Set REPOLAPSE_TEST_GO_REPO to the clone to enable it.
func TestGoRepository(t *testing.T) {
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	h, err := history.Load(context.Background(), repo, history.Options{Until: "2012-03-29T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	p := Build(h, 0)
	t.Logf("%d buildings: %q", p.Len(), p.Names)
	if n := p.Len(); n < MinBuildings || n > MaxBuildings {
		t.Errorf("%d buildings, want %d to %d", n, MinBuildings, MaxBuildings)
	}
	for path := range h.Files() {
		if b := p.Lookup(path); b < 0 || b >= p.Len() {
			t.Fatalf("Lookup(%q) = %d, out of range", path, b)
		}
	}
	// The brief burst of time-zone files must not get a building.
	for _, n := range p.Names {
		if strings.Contains(n, "zoneinfo") {
			t.Errorf("zoneinfo got a building: %q", n)
		}
	}
}

// manyTopLevel is a repository of 60 small directories at the top, a few
// larger ones, and files at the root: the kind of repository that used to
// pile everything small into one enormous "suburbs".
func manyTopLevel() *history.History {
	var all [][]string
	for i := 0; i < 60; i++ {
		all = append(all, files(fmt.Sprintf("proj%02d", i), 4+i%5))
	}
	for i := 0; i < 4; i++ {
		all = append(all, files(fmt.Sprintf("big%d", i), 90))
	}
	all = append(all, []string{"README.md", "LICENSE", "go.mod"})
	return synthetic(all...)
}

// weights is the number of files each building holds at the end.
func weights(p *Plan, h *history.History) []int {
	n := make([]int, p.Len())
	for f := range h.Files() {
		n[p.Lookup(f)]++
	}
	return n
}

func TestSuburbsIsNeverTheBiggestBuilding(t *testing.T) {
	for name, h := range map[string]*history.History{"many top-level directories": manyTopLevel(), "big tree": bigTree()} {
		p := Build(h, 0)
		w := weights(p, h)
		tallest, suburbs := 0, 0
		for i, n := range p.Names {
			if n == "suburbs" {
				suburbs = w[i]
				continue
			}
			tallest = max(tallest, w[i])
		}
		if suburbs > tallest/2 {
			t.Errorf("%s: suburbs holds %d files, the tallest other building %d: %q", name, suburbs, tallest, p.Names)
		}
		if n := p.Len(); n < MinBuildings || n > MaxBuildings {
			t.Errorf("%s: %d buildings: %q", name, n, p.Names)
		}
	}
}

func TestSmallTopLevelDirectoriesAreGrouped(t *testing.T) {
	h := manyTopLevel()
	p := Build(h, 0)
	w := weights(p, h)
	grouped := 0
	for i, n := range p.Names {
		if strings.HasPrefix(n, "[") || strings.HasPrefix(n, "misc/") {
			grouped++
			if w[i] == 0 {
				t.Errorf("an empty group: %q", n)
			}
		}
	}
	if grouped < 2 {
		t.Errorf("only %d groups of small top-level directories: %q", grouped, p.Names)
	}
	// Each of the small directories is in exactly one building, and siblings stay together
	// as far as a group has room.
	for i := 0; i < 60; i++ {
		path := fmt.Sprintf("proj%02d/f000.go", i)
		if b := p.Lookup(path); b < 0 || b >= p.Len() {
			t.Fatalf("Lookup(%q) = %d", path, b)
		}
	}
	// A group is named after the range of directories it holds, in order.
	for _, n := range p.Names {
		if strings.HasPrefix(n, "[proj") && !strings.Contains(n, "..") && !strings.HasSuffix(n, "(other)") {
			t.Errorf("a group name without a range: %q", n)
		}
	}
}

func TestMiscGathersLeftoversFromDifferentPlaces(t *testing.T) {
	// Eight areas of eleven parts of ten files. At a threshold of 100, each
	// area packs ten parts into a group and is left with one part, too light
	// to be a building. Eight such parts, from eight places, make one
	// building together.
	var all [][]string
	for i := 0; i < 6; i++ {
		all = append(all, files(fmt.Sprintf("heavy%d", i), 120))
	}
	for pi := 0; pi < 8; pi++ {
		for i := 0; i < 11; i++ {
			all = append(all, files(fmt.Sprintf("area%d/part%d", pi, i), 10))
		}
	}
	h := synthetic(all...)
	p := finish(measure(h).attempt(100))
	w := weights(p, h)
	misc := -1
	for i, n := range p.Names {
		if n == "misc/(other)" {
			misc = i
		}
		if n == "suburbs" {
			t.Errorf("a suburbs building with %d files: %q", w[i], p.Names)
		}
	}
	if misc < 0 {
		t.Fatalf("no misc building: %q", p.Names)
	}
	if w[misc] != 80 {
		t.Errorf("misc holds %d files, want 80", w[misc])
	}
	// The leftover part of each area is in it; the rest of the area is not.
	for pi := 0; pi < 8; pi++ {
		in := p.Lookup(fmt.Sprintf("area%d/part9/f000.go", pi))
		if in != misc {
			t.Errorf("area%d/part9 is in %q, want misc", pi, p.Names[in])
		}
		if out := p.Lookup(fmt.Sprintf("area%d/part0/f000.go", pi)); out == misc {
			t.Errorf("area%d/part0 is in misc", pi)
		}
	}
	// On screen the building is named after its largest member at the time, and
	// can tell its members apart.
	if m := p.Member("area3/part9/f000.go", misc); m != "part9" {
		t.Errorf("Member = %q, want part9", m)
	}
	if got := p.Districts[misc]; got != "misc" {
		t.Errorf("district %q", got)
	}
}

func TestMemberOfRootFilesInAGroup(t *testing.T) {
	h := manyTopLevel()
	p := Build(h, 0)
	b := p.Lookup("README.md")
	if m := p.Member("README.md", b); m != "(root)" && m != "" {
		// A root file is a member called "(root)" in a group of small things, or
		// belongs to a plain building with no members.
		t.Errorf("Member of README.md = %q", m)
	}
}

func TestSuburbsOnlyWhenThereIsNothingToJoin(t *testing.T) {
	// One heavy directory and one tiny one: there is nothing to group the
	// tiny one with, so it is the suburbs, and it is lighter than the rest.
	h := synthetic(files("big", 200), files("tiny", 1))
	p := Build(h, 0)
	w := weights(p, h)
	for i, n := range p.Names {
		if n == "suburbs" && w[i] > 5 {
			t.Errorf("suburbs holds %d files", w[i])
		}
	}
}

// A path that starts with a slash, which a history file may hold, must not make
// the search for the buildings run for ever.
func TestBuildEndsWithPathsThatStartWithASlash(t *testing.T) {
	h := synthetic(concat(files("src", 50), files("", 50), []string{"/top.go", "//twice.go"}))
	done := make(chan *Plan, 1)
	go func() { done <- Build(h, 14) }()
	select {
	case p := <-done:
		for _, path := range []string{"/top.go", "//twice.go", "src/f001.go"} {
			if got := p.Lookup(path); got < 0 || got >= p.Len() {
				t.Errorf("%s is in building %d of %d", path, got, p.Len())
			}
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Build did not end")
	}
}
