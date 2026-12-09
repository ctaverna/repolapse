package skyline

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// manyHours makes n commits whose times of day are all over the clock, in a
// fixed pseudo-random order, one every few hours, a date per commit.
func manyHours(n int) *history.History {
	h := &history.History{}
	seed := uint32(12345)
	for i := 0; i < n; i++ {
		seed = seed*1664525 + 1013904223
		hour := float64(seed>>8%1440) / 60
		date := time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i/10)
		h.Commits = append(h.Commits, history.Commit{
			Author: fmt.Sprintf("author%d", i%7),
			Date:   date.Format("2006-01-02"),
			Hour:   hour,
			CTime:  int64(i) * 3600,
			Changes: []history.Change{
				{Status: 'A', Path: fmt.Sprintf("dir%d/f%d.go", i%9, i)},
			},
		})
	}
	return h
}

func newCity(h *history.History, frames int) *City {
	return New(plan.Build(h, 0), h, Schedule(h.Commits, frames), 12)
}

func TestSkyNeverChangesTooFast(t *testing.T) {
	h := manyHours(3000)
	frames := 200 // about fifteen commits per frame, at all hours
	c := newCity(h, frames)
	var prevZ, prevO float64
	var signs []int // direction of the change of the zenith, per frame
	maxStep := 0.0
	for f := 1; f <= frames+30; f++ {
		c.Update(f)
		z, o := c.SkyLuminance()
		if f > 1 {
			maxStep = math.Max(maxStep, math.Max(math.Abs(z-prevZ), math.Abs(o-prevO)))
			signs = append(signs, sign(z-prevZ))
		}
		prevZ, prevO = z, o
	}
	// A little room for the rounding of colours to whole numbers.
	if maxStep > skyLimit+0.5 {
		t.Errorf("the sky's luminance changed by %.2f in one frame, limit %v", maxStep, skyLimit)
	}
	if flips := maxFlips(signs, 12); flips > 2 {
		t.Errorf("the sky changed direction %d times within 12 frames, want at most 2", flips)
	}
}

func sign(v float64) int {
	switch {
	case v > 0.01:
		return 1
	case v < -0.01:
		return -1
	}
	return 0
}

// maxFlips counts, in any window of n frames, how many times the direction
// changes, ignoring frames where nothing changed.
func maxFlips(signs []int, n int) int {
	most := 0
	for i := 0; i+n <= len(signs); i++ {
		flips, last := 0, 0
		for _, s := range signs[i : i+n] {
			if s == 0 {
				continue
			}
			if last != 0 && s != last {
				flips++
			}
			last = s
		}
		most = max(most, flips)
	}
	return most
}

func TestSkyFollowsTheCommitsWhenTheyAreSlow(t *testing.T) {
	// One commit per frame at noon, then one at midnight: the sky should
	// arrive at each, given enough frames.
	h := &history.History{}
	for i := 0; i < 20; i++ {
		hour := 12.0
		if i >= 10 {
			hour = 0.5
		}
		h.Commits = append(h.Commits, history.Commit{
			Author: "a", Date: "2005-06-15", Hour: hour, CTime: int64(i) * 60,
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("f%d.go", i)}},
		})
	}
	c := New(plan.Build(h, 0), h, oneFramePerCommit(20), 12)
	for f := 1; f <= 40; f++ {
		c.Update(f)
		if f == 10 && math.Abs(circ(c.SkyHour()-12)) > 0.5 {
			t.Errorf("at frame 10 the sky is at %.2f, want about 12", c.SkyHour())
		}
	}
	if math.Abs(circ(c.SkyHour()-0.5)) > 0.5 {
		t.Errorf("at the end the sky is at %.2f, want about 0.5", c.SkyHour())
	}
	if c.Daylight() != 0 {
		t.Errorf("daylight at night = %v", c.Daylight())
	}
	if c.Featured() == nil || c.Featured().Hour != 0.5 {
		t.Errorf("the commit on show is %+v", c.Featured())
	}
}

func TestSeasonsChangeGradually(t *testing.T) {
	h := &history.History{}
	for i, date := range []string{"2005-06-21", "2005-12-21", "2005-12-21", "2005-12-21"} {
		h.Commits = append(h.Commits, history.Commit{
			Author: "a", Date: date, Hour: 12, CTime: int64(i) * 86400 * 60,
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("f%d.go", i)}},
		})
	}
	sched := []int{1}
	for i := 0; i < 80; i++ {
		sched = append(sched, 2+min(i/20, 2))
	}
	c := New(plan.Build(h, 0), h, sched, 12)
	var prevR, prevS float64
	for f := 1; f <= len(sched); f++ {
		c.Update(f)
		sr, ss := c.Sun()
		if f > 1 {
			if math.Abs(sr-prevR) > seasonStep+1e-9 || math.Abs(ss-prevS) > seasonStep+1e-9 {
				t.Fatalf("frame %d: sunrise moved %.3f, sunset %.3f; limit %v", f, sr-prevR, ss-prevS, seasonStep)
			}
		}
		prevR, prevS = sr, ss
	}
	// December sunrise is later than June's.
	wantR, wantS := sunTimes("2005-12-21")
	sr, ss := c.Sun()
	if math.Abs(sr-wantR) > 0.01 || math.Abs(ss-wantS) > 0.01 {
		t.Errorf("the season did not arrive: %.2f..%.2f, want %.2f..%.2f", sr, ss, wantR, wantS)
	}
}

func TestSunTimes(t *testing.T) {
	sr, ss := sunTimes("2005-06-21")
	if sr > 5.6 || ss < 20 {
		t.Errorf("midsummer %.2f..%.2f, want about 5.4..20.4", sr, ss)
	}
	sr, ss = sunTimes("2005-12-21")
	if sr < 7.2 || ss > 17 {
		t.Errorf("midwinter %.2f..%.2f, want about 7.4..16.8", sr, ss)
	}
	if a, b := sunTimes("nonsense"); math.Abs(a-5.4) > 1e-9 || math.Abs(b-20.4) > 1e-9 {
		t.Errorf("an unreadable date should count as midsummer, got %.2f..%.2f", a, b)
	}
}

func TestElevationAndColours(t *testing.T) {
	sr, ss := 6.0, 18.0
	cases := []struct{ hour, want float64 }{
		{12, 6}, {6, 0}, {18, 0}, {7, 1}, {17, 1}, {0, -6}, {3, -3}, {21, -3}, {23.5, -5.5},
	}
	for _, c := range cases {
		if got := elevation(c.hour, sr, ss); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("elevation(%v) = %v, want %v", c.hour, got, c.want)
		}
	}
	z, hr := skyColors(-6)
	if z.B > 40 || hr.B > 60 {
		t.Errorf("a night sky is dark: %+v %+v", z, hr)
	}
	z, _ = skyColors(6)
	if z.B < 150 {
		t.Errorf("a day sky is blue: %+v", z)
	}
	if daylight(-5) != 0 || daylight(5) != 1 {
		t.Errorf("daylight at the extremes: %v %v", daylight(-5), daylight(5))
	}
	if circ(23)-(-1) > 1e-9 || circ(-23) != 1 {
		t.Errorf("circ(23) = %v, circ(-23) = %v", circ(23), circ(-23))
	}
}

func TestStateIsDeterministic(t *testing.T) {
	h := manyHours(1500)
	snapshot := func() string {
		c := newCity(h, 90)
		var sb strings.Builder
		for f := 1; f <= 100; f++ {
			c.Update(f)
			fmt.Fprintf(&sb, "%.6f|%d|", c.SkyHour(), c.featured)
			for _, b := range c.Buildings() {
				fmt.Fprintf(&sb, "%.4f,%.4f,%d,%d,%d;", b.X, b.Shown, b.Width, b.Crane, len(b.Lit))
			}
		}
		return sb.String()
	}
	first := snapshot()
	for i := 0; i < 3; i++ {
		if snapshot() != first {
			t.Fatalf("run %d differs from the first", i)
		}
	}
}

func TestHeightsEaseTowardTheirTarget(t *testing.T) {
	var cs [][]history.Change
	cs = append(cs, add(files("src", 12)...))
	for i := 0; i < 40; i++ {
		cs = append(cs, nil)
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
	b := c.Buildings()[0]

	c.Update(1)
	first := b.Shown
	if first <= 0 || first >= 12 {
		t.Errorf("the first frame shows %v floors, want it on its way to 12", first)
	}
	prev := first
	for f := 2; f <= len(cs); f++ {
		c.Update(f)
		if b.Shown < prev {
			t.Fatalf("frame %d: the tower shrank from %v to %v while nothing changed", f, prev, b.Shown)
		}
		prev = b.Shown
	}
	want := float64(b.Files) * 100 / float64(c.Scale())
	if math.Abs(b.Shown-want) > heightSnap {
		t.Errorf("the tower ended at %v floors, want %v", b.Shown, want)
	}
}

func TestShownHeightNeverGrowsDuringPullBack(t *testing.T) {
	// 20 steady buildings, plus one that grows and forces a pull-back.
	var cs [][]history.Change
	cs = append(cs, add(files("a", 18)...))
	cs = append(cs, add(files("b", 15)...))
	for i := 0; i < 120; i++ {
		cs = append(cs, add(fmt.Sprintf("big/g%03d.go", i)))
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
	steady := map[string]*Building{}
	for _, b := range c.Buildings() {
		if b.Name != "big" {
			steady[b.Name] = b
		}
	}
	if len(steady) == 0 {
		t.Fatalf("buildings: %v", names(c))
	}
	prev := map[string]float64{}
	pulled := false
	for f := 1; f <= len(cs); f++ {
		before := c.Scale()
		c.Update(f)
		if f > 25 && c.Scale() > before {
			pulled = true
			for name, b := range steady {
				if b.Shown > prev[name]+1e-9 {
					t.Fatalf("frame %d: %s grew from %v to %v during a pull-back", f, name, prev[name], b.Shown)
				}
			}
		}
		for name, b := range steady {
			prev[name] = b.Shown
		}
	}
	if !pulled {
		t.Errorf("the camera never pulled back")
	}
}

func names(c *City) []string {
	var out []string
	for _, b := range c.Buildings() {
		out = append(out, b.Name)
	}
	return out
}

func TestPlacementFitsTheScreenAndCentres(t *testing.T) {
	var cs [][]history.Change
	for i := 0; i < 18; i++ {
		cs = append(cs, add(files(fmt.Sprintf("d%02d", i), 15)...))
	}
	h := synth(cs...)
	for _, size := range [][2]int{{120, 40}, {80, 24}, {200, 60}, {60, 20}} {
		c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
		c.SetLayout(NewLayout(size[0], size[1]))
		for f := 1; f <= len(cs)+60; f++ {
			c.Update(f)
		}
		vis := c.Visible()
		if len(vis) < 12 {
			t.Fatalf("%v: %d visible buildings", size, len(vis))
		}
		if c.Slot() > slotMax || c.Slot() <= 0 {
			t.Errorf("%v: slot %v", size, c.Slot())
		}
		first, last := vis[0], vis[len(vis)-1]
		left := first.X
		right := last.X + float64(last.Width)
		if left < -0.5 || right > float64(size[0])+0.5 {
			t.Errorf("%v: the city spans %.1f..%.1f, outside the screen", size, left, right)
		}
		// Roughly centred.
		if gap := math.Abs(left - (float64(size[0]) - right)); gap > c.Slot()+1 {
			t.Errorf("%v: left margin %.1f, right margin %.1f", size, left, float64(size[0])-right)
		}
		for i := 1; i < len(vis); i++ {
			if vis[i].X < vis[i-1].X+float64(vis[i-1].Width)-0.5 {
				t.Errorf("%v: %s overlaps %s", size, vis[i].Name, vis[i-1].Name)
			}
		}
	}
}

func TestResizeEasesWithoutJumping(t *testing.T) {
	var cs [][]history.Change
	for i := 0; i < 15; i++ {
		cs = append(cs, add(files(fmt.Sprintf("d%02d", i), 10)...))
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
	c.SetLayout(NewLayout(200, 50))
	for f := 1; f <= len(cs)+40; f++ {
		c.Update(f)
	}
	before := map[int]float64{}
	for _, b := range c.Visible() {
		before[b.ID] = b.X
	}
	c.SetLayout(NewLayout(100, 30))
	c.Update(len(cs) + 41)
	// The slot is recomputed at once, but each tower moves only a part of
	// the way.
	for _, b := range c.Visible() {
		if moved := math.Abs(b.X - before[b.ID]); moved > 80 {
			t.Errorf("%s moved %.1f columns in one frame", b.Name, moved)
		}
	}
	for f := len(cs) + 42; f <= len(cs)+90; f++ {
		c.Update(f)
	}
	vis := c.Visible()
	last := vis[len(vis)-1]
	if last.X+float64(last.Width) > 100.5 {
		t.Errorf("after settling the city still runs to %.1f on a 100-column screen", last.X+float64(last.Width))
	}
}

func TestCranesAreFew(t *testing.T) {
	var cs [][]history.Change
	for i := 0; i < 20; i++ {
		cs = append(cs, add(files(fmt.Sprintf("d%02d", i), 5)...))
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, []int{20, 20, 20, 20, 20, 20, 20, 20, 20, 20}, 12)
	c.SetLayout(NewLayout(120, 40))
	maxCranes := 0
	for f := 1; f <= 10; f++ {
		c.Update(f)
		n := 0
		for _, b := range c.Visible() {
			if b.Crane == CraneYes && b.State == Build {
				n++
			}
		}
		maxCranes = max(maxCranes, n)
	}
	if want := 120 / craneSpacing; maxCranes > want {
		t.Errorf("%d cranes on 120 columns, want at most %d", maxCranes, want)
	}
	if maxCranes == 0 {
		t.Errorf("a city rising from nothing should have a crane")
	}
	for _, b := range c.Visible() {
		if b.State == Build && b.Crane == CraneUnset {
			t.Errorf("%s is under construction and nobody decided about its crane", b.Name)
		}
	}
}

func TestLitWindows(t *testing.T) {
	h := synth(
		add("a.go", "b.go"),
		[]history.Change{{Status: 'M', Path: "a.go"}},
		del("b.go"),
	)
	h.Commits[0].Author, h.Commits[1].Author, h.Commits[2].Author = "x", "y", "x"
	sched := make([]int, 40)
	sched[0], sched[1], sched[2] = 1, 2, 3
	for i := 3; i < len(sched); i++ {
		sched[i] = 3
	}
	c := New(plan.Build(h, 0), h, sched, 12)
	b := c.Buildings()[0]

	c.Update(1)
	if len(b.Lit) != 2 {
		t.Fatalf("after the first commit %d windows are lit, want 2", len(b.Lit))
	}
	for _, w := range b.Lit {
		if w.Kind != FileAdded || w.Frame != 1 || w.Color != c.Color("x") {
			t.Errorf("window = %+v", w)
		}
	}
	c.Update(2)
	c.Update(3)
	kinds := map[WindowKind]int{}
	for _, w := range b.Lit {
		kinds[w.Kind]++
	}
	if kinds[FileModified] != 1 || kinds[FileDeleted] != 1 || len(b.Lit) != 2 {
		t.Errorf("lit windows by kind: %v (the same path gives the same window)", kinds)
	}
	if b.TouchFrame != 3 || b.Touch != c.Color("x") {
		t.Errorf("touch = %v at frame %d", b.Touch, b.TouchFrame)
	}
	for f := 4; f <= 3+c.FadeFrames()+1; f++ {
		c.Update(f)
	}
	if len(b.Lit) != 0 {
		t.Errorf("%d windows still lit after they should have faded", len(b.Lit))
	}
}

func TestAuthorColoursAreStable(t *testing.T) {
	h := manyHours(70)
	c := newCity(h, 10)
	again := newCity(h, 10)
	seen := map[string]bool{}
	for i := 0; i < 7; i++ {
		name := fmt.Sprintf("author%d", i)
		col := c.Color(name)
		if again.Color(name) != col {
			t.Errorf("%s has a different colour in another run", name)
		}
		if seen[fmt.Sprint(col)] {
			t.Errorf("two busy authors share the colour %v", col)
		}
		seen[fmt.Sprint(col)] = true
	}
	if c.Color("stranger") != unknownAuthor {
		t.Errorf("an unknown author should be grey")
	}
	// Past the palette, colours come from the name.
	many := &history.History{}
	for i := 0; i < len(palette)+5; i++ {
		many.Commits = append(many.Commits, history.Commit{Author: fmt.Sprintf("p%02d", i)})
	}
	colors := authorColors(many.Commits)
	if len(colors) != len(palette)+5 {
		t.Errorf("%d colours", len(colors))
	}
}

func TestDemolishedBuildingIsForgotten(t *testing.T) {
	h := synth(add("a.go"), del("a.go"))
	sched := make([]int, 20)
	sched[0] = 1
	for i := 1; i < len(sched); i++ {
		sched[i] = 2
	}
	c := New(plan.Build(h, 0), h, sched, 12)
	b := c.Buildings()[0]
	for f := 1; f <= len(sched); f++ {
		c.Update(f)
	}
	if b.State != Empty || b.HasX || len(b.Lit) != 0 {
		t.Errorf("state %v, placed %v, %d lit windows", b.State, b.HasX, len(b.Lit))
	}
	if b.Shown > heightSnap {
		t.Errorf("a demolished building still shows %v floors", b.Shown)
	}
	if n := len(c.Visible()); n != 0 {
		t.Errorf("%d buildings visible in an empty city", n)
	}
}

// TestSkyOnTheHistoryOfGo checks the limits of the sky on Go from 1972 to
// Go 1.0, 60 seconds at 12 fps, and the 3 seconds that hold the last frame.
// Set REPOLAPSE_TEST_GO_REPO to a clone of golang/go to run it.
func TestSkyOnTheHistoryOfGo(t *testing.T) {
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	h, err := history.Load(context.Background(), repo, history.Options{Until: "2012-03-29T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	const frames = 720
	c := New(plan.Build(h, 0), h, Schedule(h.Commits, frames), 12)
	var prevZ, prevO float64
	var signs []int
	maxStep, maxAt := 0.0, 0
	for f := 1; f <= frames+36; f++ {
		c.Update(f)
		z, o := c.SkyLuminance()
		if f > 1 {
			if step := math.Max(math.Abs(z-prevZ), math.Abs(o-prevO)); step > maxStep {
				maxStep, maxAt = step, f
			}
			signs = append(signs, sign(z-prevZ))
		}
		prevZ, prevO = z, o
	}
	t.Logf("largest change of the sky in one frame: %.2f (frame %d), limit %v", maxStep, maxAt, skyLimit)
	if maxStep > skyLimit+0.5 {
		t.Errorf("the sky changed by %.2f in frame %d", maxStep, maxAt)
	}
	flips := maxFlips(signs, 12)
	t.Logf("most direction changes in 12 frames: %d", flips)
	if flips > 2 {
		t.Errorf("the sky changed direction %d times within 12 frames", flips)
	}
}

func TestATowerStillRisingDoesNotGrowDuringAPullBack(t *testing.T) {
	var cs [][]history.Change
	cs = append(cs, add(files("a", 60)...))
	cs = append(cs, add(files("b", 30)...))
	for i := 0; i < 20; i++ {
		cs = append(cs, nil)
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
	c.Update(1)
	c.Update(2)
	var a *Building
	for _, b := range c.Buildings() {
		if b.Name == "a" {
			a = b
		}
	}
	// The tower is lagging far below its height, and the camera moves.
	a.Shown = 5
	c.scale, c.target = 400, 800
	c.lastScale = 200 // the scale grew in this frame
	c.Update(3)
	if a.Shown > 5+1e-9 {
		t.Errorf("the tower rose from 5 to %v during a pull-back", a.Shown)
	}
	// Once the camera is still, it catches up.
	for f := 4; f <= 30; f++ {
		c.Update(f)
	}
	want := float64(a.Files) * 100 / float64(c.Scale())
	if math.Abs(a.Shown-want) > 0.5 {
		t.Errorf("the tower ended at %v floors, want about %v", a.Shown, want)
	}
}
