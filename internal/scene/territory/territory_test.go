package territory

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// commit is a commit of a test history: an author, a date and changes.
type commit struct {
	author string
	date   string
	adds   []string
	mods   []string
	dels   []string
}

func build(cs ...commit) *history.History {
	h := &history.History{Repo: "demo"}
	for i, c := range cs {
		var ch []history.Change
		for _, p := range c.adds {
			ch = append(ch, history.Change{Status: 'A', Path: p})
		}
		for _, p := range c.mods {
			ch = append(ch, history.Change{Status: 'M', Path: p})
		}
		for _, p := range c.dels {
			ch = append(ch, history.Change{Status: 'D', Path: p})
		}
		h.Commits = append(h.Commits, history.Commit{
			Hash: fmt.Sprintf("%040d", i), Short: fmt.Sprintf("%07d", i), Author: c.author,
			Date: c.date, Hour: 12, TZ: "Z", Subject: "c", Changes: ch,
		})
	}
	return h
}

// oneFramePerCommit is the schedule 1, 2, 3, ... n.
func oneFramePerCommit(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i + 1
	}
	return s
}

func newMap(h *history.History, shape Shape) *Map {
	m := New(plan.Build(h, 0), h, oneFramePerCommit(len(h.Commits)), 10, shape)
	m.SetSize(80, 24)
	return m
}

func paths(dir string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s/f%03d.go", dir, i)
	}
	return out
}

func date(day int) string {
	return time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, day).Format("2006-01-02")
}

func files(m *Map) int {
	n := 0
	for _, t := range m.Territories() {
		n += t.Files
	}
	return n
}

func TestTerritoriesAreBornAndDie(t *testing.T) {
	h := build(
		commit{author: "ann", date: date(0), adds: paths("a", 5)},
		commit{author: "bob", date: date(1), adds: paths("b", 3)},
		commit{author: "ann", date: date(2), dels: paths("b", 3)},
	)
	m := newMap(h, Blocks)
	m.Update(1)
	if got := files(m); got != 5 {
		t.Fatalf("after 1 commit: %d files, want 5", got)
	}
	m.Update(2)
	if got, n := files(m), len(m.Territories()); got != 8 || n < 1 {
		t.Fatalf("after 2 commits: %d files in %d territories", got, n)
	}
	m.Update(3)
	if got := files(m); got != 5 {
		t.Fatalf("after the delete: %d files, want 5", got)
	}
	// The tiles of the deleted files stay a little, dark, then go.
	dead := 0
	for _, g := range m.groups {
		dead += len(g.tiles) - g.live
	}
	if dead != 3 {
		t.Errorf("%d dead tiles right after the delete, want 3", dead)
	}
	for f := 4; f < 4+m.deadFrames(); f++ {
		m.Update(f)
	}
	for _, g := range m.groups {
		if len(g.tiles) != g.live {
			t.Errorf("territory %q keeps %d dead tiles", g.name, len(g.tiles)-g.live)
		}
	}
}

func TestTileColour(t *testing.T) {
	h := build(
		commit{author: "ann", date: date(0), adds: paths("a", 2)},
		commit{author: "bob", date: date(1), mods: []string{"a/f000.go"}},
		commit{author: "bob", date: date(1000), adds: []string{"a/new.go"}},
	)
	m := newMap(h, Blocks)
	m.Update(1)
	added := m.files["a/f000.go"]
	if c := m.tileColor(added, 1); c == m.colors[m.aidx["ann"]] {
		t.Errorf("a new tile does not flash")
	}
	m.Update(2)
	far := 2 + m.flashFrames()
	if got, want := m.tileColor(added, far), m.colors[m.aidx["bob"]]; got != want {
		t.Errorf("a changed tile is %v, want the colour of its last author %v", got, want)
	}
	m.Update(3)
	old := m.tileColor(m.files["a/f001.go"], 3+m.flashFrames())
	if want := dull(m.colors[m.aidx["ann"]]); distance(old, want) > 6 {
		t.Errorf("a tile untouched for 1000 days is %v, want about %v", old, want)
	}
}

func distance(a, b cell.RGB) float64 {
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func TestDeletedTileIsDarkRed(t *testing.T) {
	h := build(
		commit{author: "ann", date: date(0), adds: paths("a", 3)},
		commit{author: "ann", date: date(1), dels: []string{"a/f000.go"}},
	)
	m := newMap(h, Blocks)
	m.Update(1)
	tl := m.files["a/f000.go"]
	m.Update(2)
	if got := m.tileColor(tl, 2); got != deadTile {
		t.Errorf("a deleted tile is %v, want %v", got, deadTile)
	}
}

func TestVitality(t *testing.T) {
	g := &group{recent: map[int]float64{}}
	g.touch(0, 100)
	g.touch(0, 100)
	if v := g.vitalityAt(100); v != 2 {
		t.Fatalf("vitality %v, want 2", v)
	}
	if v := g.vitalityAt(100 + halfLife); math.Abs(v-1) > 1e-9 {
		t.Errorf("after a half-life: %v, want 1", v)
	}
	// A date that goes back does not raise the value.
	g.touch(1, 90)
	if v := g.vitalityAt(100); v != 3 {
		t.Errorf("vitality %v, want 3", v)
	}
	if g.leader() != 0 {
		t.Errorf("leader %d, want 0", g.leader())
	}

	var cs []commit
	for i := 0; i < 40; i++ {
		cs = append(cs, commit{author: "ann", date: date(i), adds: []string{fmt.Sprintf("a/x%d.go", i)}})
	}
	m := newMap(build(cs...), Blocks)
	if m.vscale < 1 {
		t.Errorf("vitality scale %v below 1", m.vscale)
	}
	for f := 1; f <= len(cs); f++ {
		m.Update(f)
		for _, tr := range m.Territories() {
			if tr.Vitality < 0 || tr.Vitality > 1 {
				t.Fatalf("frame %d: vitality %v out of 0..1", f, tr.Vitality)
			}
		}
	}
}

// growing is a history that adds files to a few folders, commit after
// commit, enough to make the map pull back several times.
func growing(n, per int) *history.History {
	var cs []commit
	for i := 0; i < n; i++ {
		dir := fmt.Sprintf("d%d", i%5)
		var adds []string
		for j := 0; j < per; j++ {
			adds = append(adds, fmt.Sprintf("%s/f%d_%d.go", dir, i, j))
		}
		cs = append(cs, commit{author: fmt.Sprintf("a%d", i%3), date: date(i), adds: adds})
	}
	return build(cs...)
}

func TestLevelOnlyGrowsAndTilesFit(t *testing.T) {
	h := growing(200, 10)
	m := newMap(h, Blocks)
	last := 0
	for f := 1; f <= len(h.Commits); f++ {
		m.Update(f)
		if m.level < last {
			t.Fatalf("frame %d: level went back from %d to %d", f, last, m.level)
		}
		last = m.level
	}
	if m.level == 0 {
		t.Fatalf("2,000 files never made the map pull back")
	}
	// Laid out at once, every living tile has a place.
	m.SetSize(80, 24)
	pw, ph := m.pixels()
	for _, r := range m.split(m.weights(m.level), round(m.rw), round(m.rh), pw, ph) {
		if have, need := m.slots(r), cells(m.groups[r.group].live, m.per()); have < need {
			t.Errorf("territory %q: %d places for %d tiles", m.groups[r.group].name, have, need)
		}
	}
	if m.rw*m.rh < 0.3*float64(pw*ph) {
		t.Errorf("map of %.0fx%.0f pixels on %dx%d: too small", m.rw, m.rh, pw, ph)
	}
}

func TestMapStartsSmallAndEases(t *testing.T) {
	h := growing(60, 3)
	m := newMap(h, Blocks)
	m.Update(1)
	pw, ph := m.pixels()
	if m.rw*m.rh > 0.25*float64(pw*ph) {
		t.Errorf("the map starts at %.0fx%.0f pixels: not small", m.rw, m.rh)
	}
	before := m.rw
	m.Update(2)
	m.Update(3)
	tw, _ := m.target(pw, ph)
	if !(m.rw > before && m.rw < tw) {
		t.Errorf("width %.1f -> %.1f, target %.1f: no easing", before, m.rw, tw)
	}
	m.SetSize(100, 30)
	pw, ph = m.pixels()
	tw, th := m.target(pw, ph)
	if m.rw != tw || m.rh != th {
		t.Errorf("after a resize the map is %.1fx%.1f, want %.1fx%.1f at once", m.rw, m.rh, tw, th)
	}
}

func TestLabelFallback(t *testing.T) {
	h := build(commit{author: "ann", date: date(0), adds: append(paths("averyverylongname", 12), paths("other", 12)...)})
	m := newMap(h, Blocks)
	m.Update(1)
	g := m.plan.Lookup("averyverylongname/f000.go")
	name := m.groups[g].name
	if len(name) < 5 {
		t.Fatalf("territory name %q: too short for the test", name)
	}
	cases := []struct {
		w           int
		name, count string
		ok          bool
	}{
		{40, name, "12", true},
		{10, skyline.Fit(name, 6), "12", true},
		{4, "", "12", true},
		{2, "", "", false},
	}
	for _, c := range cases {
		l, ok := m.newLabel(g, 0, 0, c.w)
		if ok != c.ok || l.name != c.name || l.count != c.count {
			t.Errorf("width %d: %q %q %v, want %q %q %v", c.w, l.name, l.count, ok, c.name, c.count, c.ok)
		}
	}
}

func TestSameNameGetsItsFolder(t *testing.T) {
	var cs []commit
	for i := 0; i < 30; i++ {
		cs = append(cs, commit{author: "ann", date: date(i), adds: []string{
			fmt.Sprintf("x/src/a%d.go", i), fmt.Sprintf("y/src/b%d.go", i), fmt.Sprintf("z/c%d.go", i),
		}})
	}
	m := newMap(build(cs...), Blocks)
	seen := map[string]bool{}
	for _, g := range m.groups {
		if seen[g.name] {
			t.Errorf("two territories called %q", g.name)
		}
		seen[g.name] = true
	}
}

func TestDeterministic(t *testing.T) {
	h := growing(80, 4)
	a, b := newMap(h, Blocks), newMap(h, Blocks)
	for f := 1; f <= 80; f++ {
		a.Update(f)
		b.Update(f)
		if f%20 == 0 && a.Render(f).Hash() != b.Render(f).Hash() {
			t.Fatalf("frame %d: two maps of the same history differ", f)
		}
	}
}

func TestRenderUsesOnlyCells(t *testing.T) {
	h := growing(80, 4)
	m := newMap(h, Blocks)
	m.SetHUD(AllHUD)
	m.SetName("demo")
	for f := 1; f <= 80+m.HoldFrames(); f++ {
		m.Update(f)
	}
	g := m.Render(80)
	if g.W != 80 || g.H != 24 {
		t.Fatalf("grid %dx%d", g.W, g.H)
	}
	// Every cell of the map is a half block or a blank with a colour behind
	// it (a cell whose two pixels are the same), or text.
	tiles := 0
	for _, c := range g.Cells {
		if c.Rune == '▀' || (c.Rune == ' ' && c.BG != background && c.BG != floor) {
			tiles++
		}
	}
	if tiles == 0 {
		t.Errorf("no tiles on the map")
	}
	if s := m.Summary("demo"); s == "" {
		t.Errorf("empty summary")
	}
}

func TestParseHUD(t *testing.T) {
	for in, want := range map[string]HUD{"": 0, "none": 0, "all": AllHUD, "header": Header, "summary,header": Header | Summary, "board,calendar": Board | Calendar} {
		got, err := ParseHUD(in)
		if err != nil || got != want {
			t.Errorf("ParseHUD(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"details", "nope"} {
		if _, err := ParseHUD(bad); err == nil {
			t.Errorf("ParseHUD(%q) takes it", bad)
		}
	}
}

func TestColoniesNeverTouch(t *testing.T) {
	h := growing(150, 6)
	m := newMap(h, Colony)
	for f := 1; f <= len(h.Commits); f++ {
		m.Update(f)
	}
	c := m.col
	for s, o := range c.owner {
		if o < 0 {
			continue
		}
		x, y := s%c.w, s/c.w
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				n := c.siteAt(x+dx, y+dy)
				if n >= 0 && c.owner[n] >= 0 && c.owner[n] != o {
					t.Fatalf("site %d,%d of %d touches a site of %d", x, y, o, c.owner[n])
				}
			}
		}
	}
	if len(m.pending) != 0 {
		t.Errorf("%d tiles have no site", len(m.pending))
	}
	placed := 0
	for _, g := range m.groups {
		for _, tl := range g.tiles {
			if tl.site >= 0 {
				placed++
			}
		}
	}
	if placed != m.FileCount() {
		t.Errorf("%d tiles placed for %d files", placed, m.FileCount())
	}
}

func TestColonyIsNotARectangle(t *testing.T) {
	// One folder with 400 files: its colony fills less than its box.
	h := build(commit{author: "ann", date: date(0), adds: append(paths("big", 400), paths("other", 20)...)})
	m := newMap(h, Colony)
	m.Update(1)
	g := m.plan.Lookup("big/f000.go")
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for _, tl := range m.groups[g].tiles {
		x, y := tl.site%m.col.w, tl.site/m.col.w
		minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
	}
	box := (maxX - minX + 1) * (maxY - minY + 1)
	if fill := float64(400) / float64(box); fill > 0.92 {
		t.Errorf("400 files fill %.0f%% of their box: a rectangle, not a colony", 100*fill)
	}
}

func TestColonyReusesSitesOfMovedFiles(t *testing.T) {
	h := build(
		commit{author: "ann", date: date(0), adds: append(paths("a", 30), paths("b", 30)...)},
		commit{author: "ann", date: date(1), dels: paths("a", 30)[:10], adds: []string{"a/n1.go", "a/n2.go"}},
	)
	m := newMap(h, Colony)
	m.Update(1)
	before := map[int]bool{}
	for _, tl := range m.groups[m.plan.Lookup("a/f000.go")].tiles {
		before[tl.site] = true
	}
	m.Update(2)
	for _, p := range []string{"a/n1.go", "a/n2.go"} {
		if !before[m.files[p].site] {
			t.Errorf("%s took a new site instead of the site of a deleted file", p)
		}
	}
}

func TestColonyDeterministic(t *testing.T) {
	h := growing(80, 4)
	a, b := newMap(h, Colony), newMap(h, Colony)
	for f := 1; f <= 80; f++ {
		a.Update(f)
		b.Update(f)
	}
	if a.Render(80).Hash() != b.Render(80).Hash() {
		t.Fatalf("two colonies of the same history differ")
	}
}

func TestColonyViewOnlyPullsBack(t *testing.T) {
	h := growing(150, 6)
	m := newMap(h, Colony)
	last := math.Inf(1)
	for f := 1; f <= len(h.Commits); f++ {
		m.Update(f)
		if m.col.scale > last+1e-9 {
			t.Fatalf("frame %d: the view came forward, %.3f -> %.3f", f, last, m.col.scale)
		}
		last = m.col.scale
	}
	if last >= maxSiteScale {
		t.Errorf("900 files never made the view pull back")
	}
}

func TestLivingColoniesMove(t *testing.T) {
	h := growing(60, 6)
	m := newMap(h, Colony)
	for f := 1; f <= len(h.Commits); f++ {
		m.Update(f)
	}
	// After the last commit nothing changes in the state, but the picture
	// still moves; and the same frame is the same picture.
	end := len(h.Commits)
	m.Update(end + 1)
	a, b := m.Render(end+1).Hash(), m.Render(end+6).Hash()
	if a == b {
		t.Errorf("the colonies do not move between two frames")
	}
	if a != m.Render(end+1).Hash() {
		t.Errorf("the same frame gives two pictures")
	}
}

func TestTiedColoniesComeCloser(t *testing.T) {
	// a and y always change together; z is large and changes alone.
	var cs []commit
	for i := 0; i < 30; i++ {
		adds := []string{fmt.Sprintf("a/f%d.go", i), fmt.Sprintf("y/f%d.go", i)}
		for j := 0; j < 30; j++ {
			adds = append(adds, fmt.Sprintf("z/f%d_%d.go", i, j))
		}
		cs = append(cs, commit{author: "ann", date: date(i), adds: adds})
	}
	for i := 0; i < 200; i++ {
		cs = append(cs, commit{author: "bob", date: date(30 + i), mods: []string{fmt.Sprintf("a/f%d.go", i%30), fmt.Sprintf("y/f%d.go", i%30)}})
	}
	h := build(cs...)
	m := newMap(h, Colony)
	ga, gz := m.plan.Lookup("a/f0.go"), m.plan.Lookup("y/f0.go")
	dist := func() float64 {
		c := m.col
		ax, ay := c.sumX[ga]/float64(c.count[ga]), c.sumY[ga]/float64(c.count[ga])
		zx, zy := c.sumX[gz]/float64(c.count[gz]), c.sumY[gz]/float64(c.count[gz])
		return math.Hypot(ax-zx, ay-zy)
	}
	m.Update(30)
	before := dist()
	for f := 31; f <= len(cs); f++ {
		m.Update(f)
	}
	if after := dist(); after >= before {
		t.Errorf("a and y changed together but did not come closer: %.1f -> %.1f sites", before, after)
	}
	// Moving never makes two colonies touch.
	c := m.col
	for s, o := range c.owner {
		if o < 0 {
			continue
		}
		x, y := s%c.w, s/c.w
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if n := c.siteAt(x+dx, y+dy); n >= 0 && c.owner[n] >= 0 && c.owner[n] != o {
					t.Fatalf("two colonies touch at %d,%d", x, y)
				}
			}
		}
	}
}

func TestUntiedColoniesPushApart(t *testing.T) {
	// a and b never change in the same commit: nothing pulls them together,
	// and when they are near each other the force on each points away.
	var cs []commit
	for i := 0; i < 40; i++ {
		cs = append(cs, commit{author: "ann", date: date(2 * i), adds: []string{fmt.Sprintf("a/f%d.go", i)}})
		cs = append(cs, commit{author: "bob", date: date(2*i + 1), adds: []string{fmt.Sprintf("b/f%d.go", i)}})
	}
	m := newMap(build(cs...), Colony)
	for f := 1; f <= len(cs); f++ {
		m.Update(f)
	}
	ga, gb := m.plan.Lookup("a/f0.go"), m.plan.Lookup("b/f0.go")
	c := m.col
	dx := c.sumX[gb]/float64(c.count[gb]) - c.sumX[ga]/float64(c.count[ga])
	dy := c.sumY[gb]/float64(c.count[gb]) - c.sumY[ga]/float64(c.count[ga])
	fx, fy := m.pairForce(ga)
	if fx*dx+fy*dy > 1e-9 {
		t.Errorf("a is pulled toward b, which it never changed with: force %.2f,%.2f, b at %.1f,%.1f", fx, fy, dx, dy)
	}
}

func TestSceneryOfEachShape(t *testing.T) {
	if s, err := ParseScenery(Blocks, "gaps"); err != nil || s != Gaps {
		t.Errorf("treemap gaps: %v %v", s, err)
	}
	if s, err := ParseScenery(Colony, "all"); err != nil || s != Motion|Life|Flash|Fade {
		t.Errorf("petri all: %v %v", s, err)
	}
	if s, err := ParseScenery(Blocks, "all"); err != nil || s != Gaps|Flash|Fade {
		t.Errorf("treemap all: %v %v", s, err)
	}
	for _, bad := range []struct {
		shape Shape
		list  string
	}{{Blocks, "life"}, {Colony, "gaps"}, {Blocks, "trees"}} {
		if _, err := ParseScenery(bad.shape, bad.list); err == nil {
			t.Errorf("%v takes %q", bad.shape, bad.list)
		}
	}

	// Without gaps the tiles touch; without flash a new tile has its colour.
	h := build(commit{author: "ann", date: date(0), adds: paths("a", 10)})
	m := newMap(h, Blocks)
	m.SetScenery(0)
	m.Update(1)
	if m.size(0).gap != 0 {
		t.Errorf("a gap between tiles without the gaps scenery")
	}
	if c := m.tileColor(m.files["a/f000.go"], 1); c != m.colors[m.aidx["ann"]] {
		t.Errorf("a new tile flashes without the flash scenery: %v", c)
	}

	// Without motion no colony moves.
	g := growing(150, 6)
	still := newMap(g, Colony)
	still.SetScenery(AllScenery &^ Motion)
	for f := 1; f <= len(g.Commits); f++ {
		still.Update(f)
		for i, x := range still.col.offX {
			if x != 0 || still.col.offY[i] != 0 {
				t.Fatalf("frame %d: colony %d moved without motion", f, i)
			}
		}
	}
}

func TestTickerIsTheLastRow(t *testing.T) {
	h := growing(20, 3)
	m := newMap(h, Blocks)
	m.SetHUD(Ticker)
	for f := 1; f <= 20; f++ {
		m.Update(f)
	}
	lines := m.Render(20).Lines()
	if last := lines[len(lines)-1]; !strings.Contains(last, m.Current().Short) {
		t.Errorf("the last row is not the ticker: %q", last)
	}
	_, ph := m.pixels()
	if ph != 2*(24-1) {
		t.Errorf("map of %d pixel rows with the ticker alone, want %d", ph, 2*23)
	}
}

func TestFadeTurnsOldTilesGrey(t *testing.T) {
	h := build(
		commit{author: "ann", date: date(0), adds: paths("a", 2)},
		commit{author: "bob", date: date(730), adds: []string{"b/x.go"}},
	)
	for _, fade := range []bool{true, false} {
		m := newMap(h, Blocks)
		if !fade {
			m.SetScenery(AllScenery &^ Fade)
		}
		m.Update(1)
		m.Update(2)
		old := m.tileColor(m.files["a/f000.go"], 2+m.flashFrames())
		ann := m.colors[m.aidx["ann"]]
		spread := func(c cell.RGB) int {
			return int(max(c.R, c.G, c.B)) - int(min(c.R, c.G, c.B))
		}
		if fade && spread(old) > spread(ann)/4 {
			t.Errorf("a tile untouched for two years is still coloured: %v (was %v)", old, ann)
		}
		if !fade && old != ann {
			t.Errorf("without fade a tile changed colour: %v, want %v", old, ann)
		}
	}
}
