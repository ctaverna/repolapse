package skyline

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// state is a text of everything Update moves, to see that Render leaves it
// alone.
func state(c *City) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%v|%v|%d|%d|%d|%v|", c.sky, c.slot, c.scale, c.target, c.featured, c.slotSet)
	for _, b := range c.buildings {
		fmt.Fprintf(&sb, "%s,%d,%d,%v,%v,%d,%d,%d;", b.Name, b.Files, b.State, b.X, b.Shown, b.Width, b.Crane, len(b.Lit))
	}
	fmt.Fprintf(&sb, "%v", c.events)
	return sb.String()
}

func atHour(hour float64, n int) *history.History {
	h := &history.History{}
	for i := 0; i < n; i++ {
		h.Commits = append(h.Commits, history.Commit{
			Author: "a", Date: "2005-06-15", Hour: hour, CTime: int64(i) * 3600,
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("d%d/f%d.go", i%5, i)}},
		})
	}
	return h
}

func cityAt(hour float64, frames int) *City {
	h := atHour(hour, 30)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(30), 12)
	for f := 1; f <= frames; f++ {
		c.Update(f)
	}
	return c
}

func TestRenderDoesNotChangeTheState(t *testing.T) {
	c := cityAt(14, 30)
	before := state(c)
	for f := 1; f <= 5; f++ {
		c.Render(f)
	}
	if after := state(c); after != before {
		t.Errorf("Render changed the state of the city")
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	c := cityAt(2, 30)
	for _, frame := range []int{1, 7, 30, 300} {
		a, b := c.Render(frame), c.Render(frame)
		if a.Hash() != b.Hash() {
			t.Errorf("frame %d: two renders differ", frame)
		}
	}
	// A different city built the same way gives the same picture.
	if cityAt(2, 30).Render(30).Hash() != c.Render(30).Hash() {
		t.Errorf("the same history gave different pictures")
	}
}

func TestRenderDoesNotDependOnEarlierRenders(t *testing.T) {
	h := manyHours(900)
	with := newCity(h, 60)
	without := newCity(h, 60)
	for f := 1; f <= 60; f++ {
		with.Update(f)
		with.Render(f) // drawn every frame
		without.Update(f)
	}
	if with.Render(60).Hash() != without.Render(60).Hash() {
		t.Errorf("drawing the earlier frames changed frame 60")
	}
}

func TestStarsAreOutAtNightAndGoneByDay(t *testing.T) {
	count := func(c *City) int {
		n := 0
		sky := cell.NewGrid(c.layout.W, c.layout.H)
		c.drawSky(sky, 30)
		for _, line := range sky.Lines() {
			n += strings.Count(line, "·") + strings.Count(line, "*") + strings.Count(line, "+") + strings.Count(line, ".")
		}
		return n
	}
	if night := count(cityAt(1, 30)); night < 20 {
		t.Errorf("%d stars at night", night)
	}
	if day := count(cityAt(12, 30)); day != 0 {
		t.Errorf("%d stars at noon", day)
	}
}

func TestSkyIsADarkerShadeAtNightAndTwinklesWithTheFrame(t *testing.T) {
	night, day := cityAt(1, 30), cityAt(12, 30)
	nz, _ := night.SkyColors()
	dz, _ := day.SkyColors()
	if luminance(nz) >= luminance(dz) {
		t.Errorf("night zenith %v is not darker than day %v", nz, dz)
	}
	gn := night.Render(30)
	if top := gn.At(0, 0).BG; top == (gn.At(0, night.layout.Ground-1).BG) {
		t.Errorf("the sky has no gradient: %v at both ends", top)
	}
	if night.Render(30).Hash() == night.Render(31).Hash() {
		t.Errorf("nothing moves between two frames at night (stars twinkle, cars drive)")
	}
}

func TestSunByDayMoonByNight(t *testing.T) {
	has := func(c *City, s string) bool {
		for _, line := range c.Render(30).Lines() {
			if strings.Contains(line, s) {
				return true
			}
		}
		return false
	}
	if !has(cityAt(12, 30), "▄██▄") {
		t.Errorf("no sun at noon")
	}
	if !has(cityAt(1, 30), "▄█▀") {
		t.Errorf("no moon at night")
	}
}

func TestStreetHasLaneMarksAndVehicles(t *testing.T) {
	c := cityAt(12, 30)
	g := c.Render(30)
	y := c.layout.Ground
	row := g.Lines()[y]
	if !strings.Contains(row, "─") {
		t.Errorf("no lane marks in %q", row)
	}
	if !strings.ContainsAny(row, "▄▗▖") {
		t.Errorf("no vehicles in %q", row)
	}
	// Vehicles drive: the street is not the same one frame later.
	h1, h2 := strings.Join(c.Render(30).Lines()[y:y+1], ""), strings.Join(c.Render(31).Lines()[y:y+1], "")
	if h1 == h2 {
		t.Errorf("the vehicles did not move in a frame")
	}
}

func TestRenderAnySize(t *testing.T) {
	h := manyHours(300)
	for _, size := range [][2]int{{1, 1}, {2, 2}, {10, 5}, {39, 13}, {40, 14}, {80, 24}, {120, 40}, {200, 60}, {300, 100}, {500, 3}, {3, 500}} {
		c := newCity(h, 30)
		c.SetLayout(NewLayout(size[0], size[1]))
		for f := 1; f <= 30; f++ {
			c.Update(f)
			g := c.Render(f)
			if g.W != size[0] || g.H != size[1] {
				t.Fatalf("%v: the picture is %dx%d", size, g.W, g.H)
			}
		}
	}
}
