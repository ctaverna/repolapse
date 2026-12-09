package skyline

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// pullingCity is a city that grows until the camera has to pull back, with
// many buildings so that the picture is busy.
func pullingCity(w, h int) (*City, int) {
	hist := richHistory(2400)
	frames := 160
	c := New(plan.Build(hist, 0), hist, Schedule(hist.Commits, frames), 12)
	c.SetLayout(NewLayout(w, h))
	c.SetName("acme")
	return c, frames
}

func TestCueStrength(t *testing.T) {
	c, frames := pullingCity(120, 40)
	if c.cueStrength(1) != 0 {
		t.Errorf("a city that has not moved has a cue")
	}
	var seen []float64
	sawFull, sawFadeOut := false, false
	prev := 0.0
	for f := 1; f <= frames+40; f++ {
		c.Update(f)
		k := c.cueStrength(f)
		if k < 0 || k > 1 {
			t.Fatalf("frame %d: strength %v out of 0..1", f, k)
		}
		if c.Zooming() && k == 1 {
			sawFull = true
		}
		if !c.Zooming() && k > 0 && k < prev {
			sawFadeOut = true
		}
		if c.Zooming() && c.zoomStart == f && k >= 1 {
			t.Errorf("frame %d: the cue is at full strength on the first frame of a pull-back", f)
		}
		prev = k
		seen = append(seen, k)
	}
	if !sawFull || !sawFadeOut {
		t.Errorf("full strength seen: %v, fade-out seen: %v", sawFull, sawFadeOut)
	}
	// Long after the last pull-back, nothing is left.
	if last := seen[len(seen)-1]; last != 0 {
		t.Errorf("the cue is still at %v 40 frames after the replay", last)
	}
}

func TestNothingIsDrawnWithoutAPullBack(t *testing.T) {
	c, _ := pullingCity(120, 40)
	blank := cell.NewGrid(120, 40)
	g := cell.NewGrid(120, 40)
	c.Update(1)
	c.drawZoomCue(g, 1)
	if g.Hash() != blank.Hash() {
		t.Errorf("the cue is drawn before any pull-back")
	}
}

func TestGridLinesSinkAsTheScaleGrows(t *testing.T) {
	c, frames := pullingCity(120, 40)
	prev := map[int]int{}
	checked := 0
	for f := 1; f <= frames; f++ {
		before := c.Scale()
		c.Update(f)
		now := map[int]int{}
		for _, ln := range c.gridLines() {
			if ln.Alpha < 0.05 {
				continue
			}
			now[ln.Files] = ln.Row
			if ln.Row < c.layout.Top-1 || ln.Row > c.layout.Base {
				t.Fatalf("frame %d: the line at %d files is on row %d, outside %d..%d", f, ln.Files, ln.Row, c.layout.Top-1, c.layout.Base)
			}
			if ln.Alpha > 1 || ln.Frac < 0 || ln.Frac >= 1 {
				t.Fatalf("frame %d: line %+v", f, ln)
			}
		}
		if c.Scale() > before {
			for k, row := range now {
				if p, ok := prev[k]; ok {
					checked++
					if row < p {
						t.Fatalf("frame %d: the line at %d files went up, from row %d to %d, while the camera pulled back", f, k, p, row)
					}
				}
			}
		}
		prev = now
	}
	if checked < 20 {
		t.Errorf("only %d line positions were compared", checked)
	}
}

func TestGridLinesAreFewAndRound(t *testing.T) {
	c, _ := pullingCity(120, 40)
	for _, scale := range []int{100, 125, 400, 800, 1500, 2500, 10000, 100000} {
		c.scale = scale
		lines := c.gridLines()
		if len(lines) > 14 {
			t.Errorf("scale %d: %d lines", scale, len(lines))
		}
		if len(lines) == 0 {
			t.Errorf("scale %d: no lines at all", scale)
			continue
		}
		// The lines are the multiples of a round step: 1, 2 or 5, and zeros.
		step := lines[0].Files
		s := strconv.Itoa(step)
		if !strings.ContainsAny(s[:1], "125") || strings.Trim(s[1:], "0") != "" {
			t.Errorf("scale %d: the step is %d, not a round number", scale, step)
		}
		for i, ln := range lines {
			if ln.Files != step*(i+1) {
				t.Errorf("scale %d: line %d is at %d files, want %d", scale, i, ln.Files, step*(i+1))
			}
		}
	}
}

func TestLevelsCrossFade(t *testing.T) {
	c, _ := pullingCity(120, 40)
	// As the camera pulls back from 1 to 2 files per floor, the line at 5
	// files fades out little by little, not all at once.
	lastAlpha := 2.0
	for scale := 100; scale <= 200; scale += 5 {
		c.scale = scale
		for _, ln := range c.gridLines() {
			if ln.Files == 5 {
				if ln.Alpha > lastAlpha+1e-9 {
					t.Fatalf("scale %d: the line at 5 files grew more visible (%v after %v) as the camera pulled back", scale, ln.Alpha, lastAlpha)
				}
				lastAlpha = ln.Alpha
			}
		}
	}
	if lastAlpha == 2.0 {
		t.Fatalf("the line at 5 files never showed in this range")
	}
	if lastAlpha >= 1 {
		t.Errorf("the line at 5 files did not fade")
	}
}

func TestCueNeverHidesATower(t *testing.T) {
	c, frames := pullingCity(120, 40)
	compared := 0
	for f := 1; f <= frames; f++ {
		c.Update(f)
		if c.cueStrength(f) == 0 {
			continue
		}
		with := c.Render(f)
		// The same frame without the cue.
		from := c.zoomFrom
		c.zoomFrom = 0
		without := c.Render(f)
		c.zoomFrom = from
		if with.Hash() == without.Hash() {
			t.Fatalf("frame %d: the cue changes nothing", f)
		}
		for _, b := range c.Visible() {
			if !b.HasX || b.State == Demo {
				continue
			}
			whole := int(math.Floor(b.Shown))
			left := int(math.Round(b.X))
			for y := max(c.layout.Top-1, c.layout.Base-whole+1); y <= c.layout.Base; y++ {
				for x := left; x < left+b.Width; x++ {
					a, z := with.At(x, y), without.At(x, y)
					if a == nil || z == nil {
						continue
					}
					same := *a == *z
					if a.Rune == ' ' && z.Rune == ' ' {
						same = a.BG == z.BG // nothing is drawn: the colour of a blank does not show
					}
					if !same {
						t.Fatalf("frame %d: the cue is drawn over the tower %s at %d,%d: %+v against %+v", f, b.Name, x, y, *a, *z)
					}
					compared++
				}
			}
		}
	}
	if compared == 0 {
		t.Errorf("no tower cell was compared")
	}
}

func TestCueUsesFewCells(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 40}, {200, 60}} {
		c, frames := pullingCity(size[0], size[1])
		worst, at := 0.0, 0
		for f := 1; f <= frames+20; f++ {
			c.Update(f)
			g := cell.NewGrid(size[0], size[1])
			c.drawZoomCue(g, f)
			changed := 0
			for _, cl := range g.Cells {
				if cl.Rune != ' ' {
					changed++
				}
			}
			if share := float64(changed) / float64(len(g.Cells)); share > worst {
				worst, at = share, f
			}
		}
		t.Logf("%v: at most %.1f%% of the cells (frame %d)", size, worst*100, at)
		if worst > 0.15 {
			t.Errorf("%v: the cue takes %.1f%% of the cells at frame %d, limit 15%%", size, worst*100, at)
		}
		if worst == 0 {
			t.Errorf("%v: the cue never showed", size)
		}
	}
}

func TestTicksCarryNumbersWhenThereIsRoom(t *testing.T) {
	// A small city, in the middle of a wide screen, has room for numbers.
	var cs [][]history.Change
	for i := 0; i < 5; i++ {
		cs = append(cs, add(files(fmt.Sprintf("d%d", i), 120)...))
	}
	for i := 0; i < 30; i++ {
		cs = append(cs, nil)
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
	c.SetLayout(NewLayout(200, 50))
	found := false
	for f := 1; f <= len(cs); f++ {
		c.Update(f)
		if !c.Zooming() {
			continue
		}
		g := cell.NewGrid(200, 50)
		c.drawZoomCue(g, f)
		for _, ln := range c.gridLines() {
			if ln.Alpha >= labelFrom && ln.Row >= g.Top && strings.Contains(g.Lines()[ln.Row], strconv.Itoa(ln.Files)) {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no tick had its number during a pull-back")
	}
}

func TestNoAnnouncementInAnyCueFrame(t *testing.T) {
	c, frames := pullingCity(120, 40)
	for f := 1; f <= frames; f++ {
		c.Update(f)
		g := cell.NewGrid(120, 40)
		c.drawZoomCue(g, f)
		// Whatever the cue writes, it writes only digits.
		for _, line := range g.Lines() {
			for _, r := range line {
				if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
					t.Fatalf("frame %d: the cue wrote a letter, %q", f, r)
				}
			}
		}
	}
}

// TestCueOnTheHistoryOfGo checks the cue over the 720 frames of Go from 1972
// to Go 1.0: the share of cells it takes, and that no tower is ever covered.
// Set REPOLAPSE_TEST_GO_REPO to a clone of golang/go to run it.
func TestCueOnTheHistoryOfGo(t *testing.T) {
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	h, err := history.Load(context.Background(), repo, history.Options{Until: "2012-03-29T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	c := New(plan.Build(h, 0), h, Schedule(h.Commits, 720), 12)
	c.SetLayout(NewLayout(120, 40))
	worst, zooming := 0.0, 0
	for f := 1; f <= 720; f++ {
		c.Update(f)
		g := cell.NewGrid(120, 40)
		c.drawZoomCue(g, f)
		n := 0
		for _, cl := range g.Cells {
			if cl.Rune != ' ' {
				n++
			}
		}
		worst = math.Max(worst, float64(n)/float64(len(g.Cells)))
		if c.Zooming() {
			zooming++
		}
	}
	t.Logf("the camera pulled back in %d of 720 frames; the cue took at most %.1f%% of the cells", zooming, worst*100)
	if worst > 0.15 {
		t.Errorf("the cue took %.1f%% of the cells", worst*100)
	}
}

// TestShownHeightsOnTheHistoryOfGo checks, over the 720 frames of Go, that a
// tower that has not gained or lost a file never grows while the camera pulls
// back.
func TestShownHeightsOnTheHistoryOfGo(t *testing.T) {
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	h, err := history.Load(context.Background(), repo, history.Options{Until: "2012-03-29T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	c := New(plan.Build(h, 0), h, Schedule(h.Commits, 720), 12)
	c.SetLayout(NewLayout(120, 40))
	type seen struct {
		files int
		shown float64
		state State
	}
	prev := map[int]seen{}
	compared := 0
	for f := 1; f <= 720; f++ {
		scale := c.Scale()
		c.Update(f)
		pulled := c.Scale() > scale
		for _, b := range c.Buildings() {
			if p, ok := prev[b.ID]; ok && pulled && b.Files == p.files && b.State == Up && p.state == Up {
				compared++
				if b.Shown > p.shown+1e-9 {
					t.Fatalf("frame %d: %s grew from %v to %v floors while the camera pulled back", f, b.Name, p.shown, b.Shown)
				}
			}
			prev[b.ID] = seen{b.Files, b.Shown, b.State}
		}
	}
	t.Logf("compared %d tower heights during pull-backs", compared)
	if compared == 0 {
		t.Errorf("nothing was compared")
	}
}
