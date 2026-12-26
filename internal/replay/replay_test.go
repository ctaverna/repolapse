package replay

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

func load(t testing.TB, dir string) *history.History {
	t.Helper()
	h, err := history.Load(context.Background(), dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func cityRepo(t *testing.T) *history.History {
	r := testrepo.New(t)
	for i := 0; i < 6; i++ {
		for j := 0; j < 5; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Author("Grace Hopper")
	r.Write("doc/readme.md", "r")
	r.Commit("docs")
	r.Remove("src/m1/f1.go")
	r.Commit("remove")
	return load(t, r.Dir)
}

func TestFrameCount(t *testing.T) {
	for _, c := range []struct {
		d    float64
		fps  int
		want int
	}{{60, 12, 720}, {0.01, 1, 1}, {2.5, 1, 2}, {3.5, 1, 4}, {0, 12, 1}} {
		if got := FrameCount(c.d, c.fps); got != c.want {
			t.Errorf("FrameCount(%v, %d) = %d, want %d", c.d, c.fps, got, c.want)
		}
	}
}

func TestStepsAreFramesAndHeldFrames(t *testing.T) {
	r := New(cityRepo(t), "demo", Timing{Frames: 60}, 12)
	if r.Frames() != 60 || r.Steps() <= 60 {
		t.Errorf("frames %d, steps %d", r.Frames(), r.Steps())
	}
}

// A jump gives the picture that playing every frame gives.
func TestJumpEqualsFrameByFrame(t *testing.T) {
	h := cityRepo(t)
	slow := New(h, "demo", Timing{Frames: 60}, 12)
	fast := New(h, "demo", Timing{Frames: 60}, 12)
	for _, step := range []int{1, 7, 30, 31, 59, 60, 61} {
		step = min(step, slow.Steps())
		var want uint64
		for f := 1; f <= step; f++ {
			if f > slow.applied {
				want = slow.Grid(f).Hash()
			}
		}
		if got := fast.Grid(step).Hash(); got != want {
			t.Errorf("step %d: a jump gives another picture than playing", step)
		}
	}
}

// Going back gives the picture of a fresh run.
func TestGoingBackEqualsAFreshRun(t *testing.T) {
	h := cityRepo(t)
	r := New(h, "demo", Timing{Frames: 60}, 12)
	r.Grid(55)
	for _, step := range []int{20, 3, 1, 40, 10} {
		got := r.Grid(step).Hash()
		if want := New(h, "demo", Timing{Frames: 60}, 12).Grid(step).Hash(); got != want {
			t.Errorf("step %d after going back differs from a fresh run", step)
		}
	}
}

func TestStepOutsideTheRangeIsMovedIn(t *testing.T) {
	r := New(cityRepo(t), "demo", Timing{Frames: 60}, 12)
	first := New(cityRepo(t), "demo", Timing{Frames: 60}, 12).Grid(1).Hash()
	if r.Grid(-5).Hash() != first || r.Grid(0).Hash() != first {
		t.Errorf("a step before the first is not the first")
	}
	last := r.Grid(r.Steps()).Hash()
	if r.Grid(r.Steps()+100).Hash() != last {
		t.Errorf("a step after the last is not the last")
	}
}

func TestSizeChangeKeepsTheReplayGoing(t *testing.T) {
	r := New(cityRepo(t), "demo", Timing{Frames: 60}, 12)
	r.SetSize(100, 30)
	a := r.Grid(30)
	if a.W != 100 || a.H != 30 {
		t.Fatalf("grid is %dx%d", a.W, a.H)
	}
	r.SetSize(80, 24)
	b := r.Grid(31)
	if b.W != 80 || b.H != 24 {
		t.Fatalf("grid after resize is %dx%d", b.W, b.H)
	}
	// Going back keeps the size.
	if c := r.Grid(2); c.W != 80 || c.H != 24 {
		t.Errorf("grid after going back is %dx%d", c.W, c.H)
	}
}

// Seeking back on a big history costs a pass over the frames. Set
// REPOLAPSE_TEST_GO_REPO to a clone of golang/go to measure it.
func TestSeekBackOnGo(t *testing.T) {
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	h := load(t, repo)
	r := New(h, "go", Timing{Frames: 720}, 12)
	start := time.Now()
	r.Grid(r.Steps())
	t.Logf("to the last step: %v", time.Since(start).Round(time.Millisecond))
	start = time.Now()
	r.Grid(10)
	t.Logf("back to step 10: %v", time.Since(start).Round(time.Millisecond))
	start = time.Now()
	r.Grid(500)
	t.Logf("on to step 500: %v", time.Since(start).Round(time.Millisecond))
}

func TestSummary(t *testing.T) {
	r := New(cityRepo(t), "demo", Timing{Frames: 60}, 12)
	r.Grid(r.Steps())
	got := Summary("demo", r.Scene())
	if !strings.HasPrefix(got, "demo: 8 commits, 2 authors, ") || !strings.HasSuffix(got, " buildings.") {
		t.Errorf("summary %q", got)
	}
}

func TestStepAtFindsTheFirstFrameWithACommitOfThatDateOrLater(t *testing.T) {
	h := cityRepo(t)
	r := New(h, "demo", Timing{Frames: 40}, 10)
	last := h.Commits[len(h.Commits)-1].Date

	step, ok := r.StepAt(h.Commits[0].Date)
	if !ok || step != 1 {
		t.Errorf("the first date: step %d, %v", step, ok)
	}
	// Before every commit it is the first frame that has one.
	if before, ok := r.StepAt("1999-01-01"); !ok || before != 1 {
		t.Errorf("before the history: step %d, %v", before, ok)
	}
	step, ok = r.StepAt(last)
	if !ok || step < 1 || step > r.Frames() {
		t.Fatalf("the last date: step %d, %v", step, ok)
	}
	// It is the first: the commit of the frame before is earlier, and the
	// frame itself has one of that date or later.
	if cur := r.Scene().Current(); cur == nil || cur.Date < last {
		t.Errorf("the scene is at %v, not at a commit of %s", cur, last)
	}
	if step > 1 {
		again := New(h, "demo", Timing{Frames: 40}, 10)
		again.Grid(step - 1)
		if cur := again.Scene().Current(); cur != nil && cur.Date >= last {
			t.Errorf("frame %d already has a commit of %s", step-1, last)
		}
	}
	// A longer text is cut to the date, and the search restarts from the
	// first frame, wherever the replay was.
	r.Grid(r.Frames())
	if again, ok := r.StepAt(last + "T10:00:00"); !ok || again != step {
		t.Errorf("a date with a time: step %d, %v, want %d", again, ok, step)
	}
	if _, ok := r.StepAt("2999-01-01"); ok {
		t.Error("a date after the last commit was found")
	}
	// The picture of the step is that of playing every frame.
	if _, ok := r.StepAt(last); !ok {
		t.Fatal("not found")
	}
	got := r.Grid(step)
	want := New(h, "demo", Timing{Frames: 40}, 10).Grid(step)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Error("the picture after StepAt differs from the picture of the same step played frame by frame")
	}
}

// The picture of a date never shows a commit before it, in any style, even
// with several commits in a frame, and the last date has a picture.
func TestStepAtShowsACommitOfTheDateOrLater(t *testing.T) {
	r := testrepo.New(t)
	for i := 0; i < 24; i++ {
		r.Write(fmt.Sprintf("src/m%d/f.go", i%4), fmt.Sprint(i))
		r.Commit(fmt.Sprintf("change %d", i))
		r.Skip(7 * time.Hour)
	}
	h := load(t, r.Dir)
	dates := map[string]bool{}
	for _, c := range h.Commits {
		dates[c.Date] = true
	}
	if len(dates) < 4 {
		t.Fatalf("only %d distinct dates", len(dates))
	}
	last := h.Commits[len(h.Commits)-1].Date
	for _, style := range Styles {
		look, err := ParseLook(style, "", "")
		if err != nil {
			t.Fatal(err)
		}
		for _, frames := range []int{5, 12, 40} {
			rp := New(h, "demo", Timing{Frames: frames}, 10)
			rp.SetLook(look)
			for date := range dates {
				step, ok := rp.StepAt(date)
				if !ok {
					t.Fatalf("%s, %d frames: no step for %s", style, frames, date)
				}
				if step < 1 || step > rp.Steps() {
					t.Fatalf("%s, %d frames, %s: step %d of %d", style, frames, date, step, rp.Steps())
				}
				got := rp.Grid(step)
				if shown := shownCommit(rp.Scene()); shown == nil || shown.Date < date {
					t.Errorf("%s, %d frames: the picture of %s shows %v", style, frames, date, shown)
				}
				// The picture is that of playing every frame.
				played := New(h, "demo", Timing{Frames: frames}, 10)
				played.SetLook(look)
				if fmt.Sprint(got) != fmt.Sprint(played.Grid(step)) {
					t.Errorf("%s, %d frames, %s: the picture differs from playing every frame", style, frames, date)
				}
			}
			if _, ok := rp.StepAt(last); !ok {
				t.Errorf("%s, %d frames: the last date has no picture", style, frames)
			}
			if _, ok := rp.StepAt("2999-01-01"); ok {
				t.Errorf("%s, %d frames: a date after the last commit was found", style, frames)
			}
		}
	}
}
