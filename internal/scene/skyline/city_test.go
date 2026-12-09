package skyline

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

// oneFramePerCommit is the schedule 1, 2, 3, ... n.
func oneFramePerCommit(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i + 1
	}
	return s
}

func load(t *testing.T, r *testrepo.Repo) *history.History {
	t.Helper()
	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func sumFiles(c *City) int {
	n := 0
	for _, b := range c.Buildings() {
		n += b.Files
	}
	return n
}

func lsTreeCount(r *testrepo.Repo, hash string) int {
	out := r.Git("ls-tree", "-r", "--name-only", hash)
	if out == "" {
		return 0
	}
	return len(strings.Split(out, "\n"))
}

// A repository with several directories, authors, deletions, a merge and an
// unrelated root.
func buildRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	for i := 0; i < 6; i++ {
		for j := 0; j < 8; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Author("Grace Hopper")
	r.Write("doc/a.md", "a")
	r.Write("doc/b.md", "b")
	r.Commit("docs")
	r.Write("src/m0/f0.go", "changed")
	r.Commit("modify")
	r.Remove("src/m1/f1.go")
	r.Remove("src/m1/f2.go")
	r.Commit("delete two")

	r.Git("checkout", "-q", "-b", "side")
	r.Write("side/s.txt", "s")
	r.Commit("side work")
	r.Git("checkout", "-q", "main")
	r.Write("main-only.txt", "m")
	r.Commit("main work")
	r.Tick()
	r.Git("merge", "-q", "--no-ff", "-m", "merge side", "side")

	r.Author("Ada Lovelace")
	r.Remove("doc/a.md")
	r.Commit("drop a doc")
	return r
}

func TestFilesMatchGitAfterEveryCommit(t *testing.T) {
	r := buildRepo(t)
	h := load(t, r)
	p := plan.Build(h, 0)
	c := New(p, h, oneFramePerCommit(len(h.Commits)), 12)

	for f := 1; f <= len(h.Commits); f++ {
		c.Update(f)
		want := lsTreeCount(r, h.Commits[f-1].Hash)
		if got := c.FileCount(); got != want {
			t.Fatalf("frame %d: city has %d files, git ls-tree has %d", f, got, want)
		}
		if got := sumFiles(c); got != want {
			t.Fatalf("frame %d: buildings add up to %d files, git ls-tree has %d", f, got, want)
		}
		if c.Applied() != f {
			t.Fatalf("frame %d: applied %d commits", f, c.Applied())
		}
	}
}

func TestAuthorsMatchShortlog(t *testing.T) {
	r := buildRepo(t)
	h := load(t, r)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(h.Commits)), 12)
	for f := 1; f <= len(h.Commits); f++ {
		c.Update(f)
	}

	want := map[string]int{}
	for _, line := range strings.Split(r.Git("shortlog", "-sn", "HEAD"), "\n") {
		fields := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		n, err := strconv.Atoi(fields[0])
		if err != nil {
			t.Fatalf("shortlog line %q: %v", line, err)
		}
		want[fields[1]] = n
	}
	got := map[string]int{}
	for _, a := range c.Authors(0) {
		got[a.Name] = a.Commits
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("authors = %v, want %v", got, want)
	}
	top := c.Authors(1)
	if len(top) != 1 || top[0].Commits < c.Authors(0)[len(c.Authors(0))-1].Commits {
		t.Errorf("Authors(1) = %v", top)
	}
}

func TestSchedulePacesTheReplay(t *testing.T) {
	r := buildRepo(t)
	h := load(t, r)
	frames := 7
	sched := Schedule(h.Commits, frames)
	c := New(plan.Build(h, 0), h, sched, 12)
	for f := 1; f <= frames; f++ {
		c.Update(f)
		if c.Applied() != sched[f-1] {
			t.Fatalf("frame %d: applied %d, schedule says %d", f, c.Applied(), sched[f-1])
		}
	}
	if c.Applied() != c.Total() {
		t.Errorf("applied %d of %d commits at the last frame", c.Applied(), c.Total())
	}
	// Frames past the end keep the final state.
	c.Update(frames + 10)
	if c.Applied() != c.Total() {
		t.Errorf("after the end: applied %d of %d", c.Applied(), c.Total())
	}
	if c.Current() != &h.Commits[len(h.Commits)-1] {
		t.Errorf("Current is not the last commit")
	}
}

func TestBeforeTheFirstFrame(t *testing.T) {
	r := buildRepo(t)
	h := load(t, r)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(h.Commits)), 12)
	if c.Current() != nil || c.Applied() != 0 || c.FileCount() != 0 {
		t.Errorf("a new city should be empty: applied %d, files %d", c.Applied(), c.FileCount())
	}
	if len(c.Standing()) != 0 {
		t.Errorf("a new city has standing buildings")
	}
}

// synth makes a history in memory.
func synth(commits ...[]history.Change) *history.History {
	h := &history.History{}
	for i, ch := range commits {
		h.Commits = append(h.Commits, history.Commit{
			Author:  "A",
			Changes: ch,
			CTime:   int64(i) * 3600,
		})
	}
	return h
}

func add(paths ...string) []history.Change {
	var out []history.Change
	for _, p := range paths {
		out = append(out, history.Change{Status: 'A', Path: p})
	}
	return out
}

func del(paths ...string) []history.Change {
	var out []history.Change
	for _, p := range paths {
		out = append(out, history.Change{Status: 'D', Path: p})
	}
	return out
}

func TestBuildingLifeCycle(t *testing.T) {
	// fps 2: construction lasts 3 frames, demolition 2.
	h := synth(add("a.go"), del("a.go"))
	sched := []int{1, 1, 1, 1, 2, 2, 2, 2}
	c := New(plan.Build(h, 0), h, sched, 2)
	if c.buildFrames != 3 || c.demoFrames != 2 {
		t.Fatalf("build %d, demo %d frames; want 3 and 2", c.buildFrames, c.demoFrames)
	}
	b := c.Buildings()[0]

	want := []State{Build, Build, Build, Up, Demo, Demo, Empty, Empty}
	for f := 1; f <= len(want); f++ {
		c.Update(f)
		if b.State != want[f-1] {
			t.Errorf("frame %d: state %v, want %v", f, b.State, want[f-1])
		}
	}
	if !b.Ever {
		t.Errorf("Ever should be true")
	}
	ev := c.Events()
	if len(ev) != 2 || ev[0] != (Event{1, GoingUp, 0}) || ev[1] != (Event{5, ComingDown, 0}) {
		t.Errorf("events = %+v", ev)
	}
}

func TestBuildingCanRiseAgain(t *testing.T) {
	h := synth(add("a.go"), del("a.go"), add("a.go"))
	sched := []int{1, 2, 3}
	c := New(plan.Build(h, 0), h, sched, 12)
	b := c.Buildings()[0]
	c.Update(1)
	c.Update(2)
	if b.State != Demo {
		t.Fatalf("state %v after deletion, want demo", b.State)
	}
	c.Update(3)
	if b.State != Build || b.Since != 3 {
		t.Errorf("state %v since %d, want build since 3", b.State, b.Since)
	}
}

func TestInitialFilesStandFromTheStart(t *testing.T) {
	h := synth(add("new.go"))
	h.Initial = []string{"old1.go", "old2.go", "dir/old3.go"}
	c := New(plan.Build(h, 0), h, []int{1}, 12)
	if c.FileCount() != 3 || sumFiles(c) != 3 {
		t.Errorf("files %d, buildings %d; want 3", c.FileCount(), sumFiles(c))
	}
	for _, b := range c.Standing() {
		if b.State != Up || !b.Ever {
			t.Errorf("building %q: state %v, ever %v; want up and true", b.Name, b.State, b.Ever)
		}
	}
	c.Update(1)
	if c.FileCount() != 4 {
		t.Errorf("after the commit: %d files, want 4", c.FileCount())
	}
}

func TestModifyAndMissingDelete(t *testing.T) {
	h := synth(
		add("a.go"),
		[]history.Change{{Status: 'M', Path: "a.go"}},
		del("never-existed.go"),
		[]history.Change{{Status: 'M', Path: "surprise.go"}}, // defensive: unknown file
		[]history.Change{{Status: 'A', Path: "a.go"}},        // already there
	)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(5), 12)
	wantFiles := []int{1, 1, 1, 2, 2}
	for f := 1; f <= 5; f++ {
		c.Update(f)
		if got := c.FileCount(); got != wantFiles[f-1] {
			t.Errorf("frame %d: %d files, want %d", f, got, wantFiles[f-1])
		}
		if sumFiles(c) != c.FileCount() {
			t.Errorf("frame %d: buildings %d, city %d", f, sumFiles(c), c.FileCount())
		}
	}
}

func TestEventLogIsBounded(t *testing.T) {
	c := &City{}
	for i := 0; i < 1000; i++ {
		c.addEvent(Event{Frame: i})
	}
	if n := len(c.Events()); n > eventsKept {
		t.Errorf("%d events kept, want at most %d", n, eventsKept)
	}
	last := c.Events()[len(c.Events())-1]
	if last.Frame != 999 {
		t.Errorf("newest event is frame %d, want 999", last.Frame)
	}
}

func TestFramesFor(t *testing.T) {
	cases := []struct {
		seconds float64
		fps     int
		want    int
	}{
		{1.6, 12, 19}, // 19.2
		{1.2, 12, 14}, // 14.4
		{1.6, 2, 3},   // 3.2
		{1.2, 2, 2},   // 2.4
		{1.6, 1, 2},   // 1.6 rounds to 2
		{1.2, 1, 2},   // 1.2 rounds to 1, raised to the minimum of 2
		{1.6, 25, 40}, // 40
	}
	for _, c := range cases {
		if got := framesFor(c.seconds, c.fps); got != c.want {
			t.Errorf("framesFor(%v, %d) = %d, want %d", c.seconds, c.fps, got, c.want)
		}
	}
}

func TestDisplayName(t *testing.T) {
	b := &Building{Label: "lib", members: map[string]int{}}

	b.refreshDisplay()
	if b.Display != "lib" {
		t.Errorf("empty building shows %q, want its label", b.Display)
	}

	b.members["alpha"] = 5
	b.refreshDisplay()
	if b.Display != "alpha" {
		t.Errorf("one member: %q, want alpha", b.Display)
	}

	// A second member makes company: "+". The first keeps the name while
	// it is not clearly beaten.
	b.members["beta"] = 6
	b.refreshDisplay()
	if b.Display != "alpha+" {
		t.Errorf("close members: %q, want alpha+", b.Display)
	}

	// 5*1.25+2 = 8.25: nine files beat it.
	b.members["beta"] = 9
	b.refreshDisplay()
	if b.Display != "beta+" {
		t.Errorf("clear winner: %q, want beta+", b.Display)
	}

	// The old name does not come back unless it clearly wins again.
	b.members["alpha"] = 11 // 9*1.25+2 = 13.25
	b.refreshDisplay()
	if b.Display != "beta+" {
		t.Errorf("hysteresis: %q, want beta+", b.Display)
	}

	b.members["beta"] = 0
	b.refreshDisplay()
	if b.Display != "alpha" {
		t.Errorf("only alpha left: %q, want alpha", b.Display)
	}

	// A member named "" means a building that is not a group.
	b.members[""] = 3
	b.refreshDisplay()
	if b.Display != "lib" {
		t.Errorf("plain member: %q, want the label", b.Display)
	}
}

func TestDisplayNameTieBreaksByName(t *testing.T) {
	for i := 0; i < 20; i++ {
		b := &Building{Label: "x", members: map[string]int{"b": 4, "a": 4, "c": 4}}
		b.refreshDisplay()
		if b.Display != "c+" {
			t.Fatalf("run %d: %q, want c+ (the greatest name wins a tie)", i, b.Display)
		}
	}
}

func TestUpdateIsDeterministic(t *testing.T) {
	r := buildRepo(t)
	h := load(t, r)
	snapshot := func() string {
		c := New(plan.Build(h, 0), h, Schedule(h.Commits, 30), 12)
		var sb strings.Builder
		for f := 1; f <= 40; f++ {
			c.Update(f)
			for _, b := range c.Buildings() {
				fmt.Fprintf(&sb, "%d:%s:%d:%v:%d;", f, b.Display, b.Files, b.State, b.Since)
			}
		}
		fmt.Fprintf(&sb, "%+v", c.Events())
		return sb.String()
	}
	first := snapshot()
	for i := 0; i < 5; i++ {
		if got := snapshot(); got != first {
			t.Fatalf("run %d differs from the first", i)
		}
	}
}
