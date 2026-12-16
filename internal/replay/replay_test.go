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
	r := New(cityRepo(t), "demo", 60, 12)
	if r.Frames() != 60 || r.Steps() <= 60 {
		t.Errorf("frames %d, steps %d", r.Frames(), r.Steps())
	}
}

// A jump gives the picture that playing every frame gives.
func TestJumpEqualsFrameByFrame(t *testing.T) {
	h := cityRepo(t)
	slow := New(h, "demo", 60, 12)
	fast := New(h, "demo", 60, 12)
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
	r := New(h, "demo", 60, 12)
	r.Grid(55)
	for _, step := range []int{20, 3, 1, 40, 10} {
		got := r.Grid(step).Hash()
		if want := New(h, "demo", 60, 12).Grid(step).Hash(); got != want {
			t.Errorf("step %d after going back differs from a fresh run", step)
		}
	}
}

func TestStepOutsideTheRangeIsMovedIn(t *testing.T) {
	r := New(cityRepo(t), "demo", 60, 12)
	first := New(cityRepo(t), "demo", 60, 12).Grid(1).Hash()
	if r.Grid(-5).Hash() != first || r.Grid(0).Hash() != first {
		t.Errorf("a step before the first is not the first")
	}
	last := r.Grid(r.Steps()).Hash()
	if r.Grid(r.Steps()+100).Hash() != last {
		t.Errorf("a step after the last is not the last")
	}
}

func TestSizeChangeKeepsTheReplayGoing(t *testing.T) {
	r := New(cityRepo(t), "demo", 60, 12)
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
	r := New(h, "go", 720, 12)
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

func TestGroupDigits(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 12795: "12,795", 1234567: "1,234,567"} {
		if got := groupDigits(n); got != want {
			t.Errorf("groupDigits(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestSummary(t *testing.T) {
	r := New(cityRepo(t), "demo", 60, 12)
	r.Grid(r.Steps())
	got := Summary("demo", r.City())
	if !strings.HasPrefix(got, "demo: 8 commits, 2 authors, ") || !strings.HasSuffix(got, " buildings.") {
		t.Errorf("summary %q", got)
	}
}
