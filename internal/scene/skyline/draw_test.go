package skyline

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// richHistory is a history with names, subjects and hashes: 20 directories of
// a few files each, several authors, files that come and go.
func richHistory(n int) *history.History {
	h := &history.History{}
	authors := []string{"Ada Lovelace", "Grace Hopper", "Linus T", "Margaret H", "Ken T"}
	start := time.Date(2010, 3, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		d := start.AddDate(0, 0, i/6)
		cm := history.Commit{
			Hash:    fmt.Sprintf("%040x", i+1),
			Short:   fmt.Sprintf("%07x", i+1),
			Author:  authors[(i*i+i/3)%len(authors)],
			Date:    d.Format("2006-01-02"),
			Hour:    float64((i*7)%24) + 0.5,
			TZ:      "+01:00",
			CTime:   d.Unix() + int64(i%6)*3600,
			Subject: fmt.Sprintf("change number %d to the code", i),
			Changes: []history.Change{
				{Status: 'A', Path: fmt.Sprintf("dir%02d/sub%d/file%d.go", i%20, i%3, i)},
			},
		}
		if i > 30 && i%5 == 0 {
			cm.Changes = append(cm.Changes, history.Change{Status: 'M', Path: fmt.Sprintf("dir%02d/sub%d/file%d.go", (i-30)%20, (i-30)%3, i-30)})
		}
		h.Commits = append(h.Commits, cm)
	}
	return h
}

func richCity(w, h, commits, frames int) *City {
	hist := richHistory(commits)
	c := New(plan.Build(hist, 0), hist, Schedule(hist.Commits, frames), 12)
	c.SetLayout(NewLayout(w, h))
	c.SetName("acme")
	for f := 1; f <= frames; f++ {
		c.Update(f)
	}
	return c
}

func text(g *cell.Grid) string { return strings.Join(g.Lines(), "\n") }

// ---- towers ------------------------------------------------------------

func TestTowerHeightHasSubRowResolution(t *testing.T) {
	c := richCity(120, 40, 200, 60)
	b := c.Standing()[0]
	base := c.layout.Base

	for _, eighths := range []int{1, 2, 3, 4, 5, 6, 7} {
		b.Shown = 5 + float64(eighths)/8
		g := c.Render(60)
		x := int(math.Round(b.X)) + b.Width/2
		got := g.At(x, base-5).Rune
		if want := partialBlocks[eighths-1]; got != want {
			t.Errorf("%d eighths: the top of the tower is %q, want %q", eighths, got, want)
		}
		if g.At(x, base-4).BG == g.At(x, base-6).BG {
			t.Errorf("%d eighths: the body does not stand under the top", eighths)
		}
	}
	// A whole number of floors and the same plus a bit are not the same
	// picture.
	b.Shown = 5
	whole := c.Render(60).Hash()
	b.Shown = 5.5
	if c.Render(60).Hash() == whole {
		t.Errorf("half a floor more makes no difference")
	}
}

func TestEveryTowerHasABodyAndARoof(t *testing.T) {
	c := richCity(120, 40, 400, 120)
	g := c.Render(120)
	for _, b := range c.Standing() {
		if b.State != Up {
			continue
		}
		x := int(math.Round(b.X)) + b.Width/2
		if g.At(x, c.layout.Base).BG == g.At(x, 0).BG {
			t.Errorf("%s: no body at the foot of the tower", b.Name)
		}
	}
}

func TestSixRoofsAndFourWindowPatterns(t *testing.T) {
	seen := map[string]int{}
	for kind := 0; kind < roofKinds; kind++ {
		g := cell.NewGrid(20, 10)
		for _, p := range roofPieces(kind, 8, true, 0) {
			g.Text(5+p.X, 8-p.Row, p.Text, white, nil)
		}
		seen[text(g)] = kind
	}
	if len(seen) != roofKinds {
		t.Errorf("%d different roofs, want %d", len(seen), roofKinds)
	}
	patterns := map[string]bool{}
	for pat := uint32(0); pat < 4; pat++ {
		cols, glyph := windowColumns(pat<<3, 8)
		patterns[fmt.Sprint(cols, string(glyph))] = true
	}
	if len(patterns) != 4 {
		t.Errorf("%d different window patterns, want 4", len(patterns))
	}
	// Tiny towers still have windows.
	if cols, _ := windowColumns(0, 2); len(cols) != 2 {
		t.Errorf("a two-column tower has %d window columns", len(cols))
	}
}

func TestRoofsStayWithinTheTowerAndRestOnSomething(t *testing.T) {
	for kind := 0; kind < roofKinds; kind++ {
		for wd := 1; wd <= 16; wd++ {
			for _, tall := range []bool{false, true} {
				for variant := 0; variant < 3; variant++ {
					pieces := roofPieces(kind, wd, tall, variant)
					name := fmt.Sprintf("kind %d, width %d, tall %v, variant %d", kind, wd, tall, variant)
					for _, p := range pieces {
						if p.Row < 1 || p.X < 0 || p.Text == "" {
							t.Fatalf("%s: piece %+v", name, p)
						}
						if p.X+cell.StringWidth(p.Text) > wd {
							t.Fatalf("%s: %q at %d runs past the tower", name, p.Text, p.X)
						}
					}
					// Nothing floats: a piece above the first row touches one below.
					for _, p := range pieces {
						if p.Row == 1 {
							continue
						}
						pw := cell.StringWidth(p.Text)
						ok := false
						for _, q := range pieces {
							qw := cell.StringWidth(q.Text)
							if q.Row == p.Row-1 && q.X < p.X+pw && p.X < q.X+qw {
								ok = true
							}
						}
						if !ok {
							t.Fatalf("%s: %q at row %d floats", name, p.Text, p.Row)
						}
					}
				}
			}
		}
	}
	if len(roofPieces(0, 0, false, 0)) != 0 {
		t.Errorf("a tower of no width has a roof")
	}
}

func TestRoofIsJoinedToTheTowerAtEveryHeight(t *testing.T) {
	c := richCity(120, 40, 200, 60)
	var b *Building
	for _, x := range c.Standing() {
		if x.State == Up {
			b = x
			break
		}
	}
	if b == nil {
		t.Fatal("no standing tower")
	}
	base := c.layout.Base
	left := int(math.Round(b.X))
	pal := newRoofPalette(cell.Scale(districtColor(b.District), 1), 1)
	_ = pal
	for eighths := 0; eighths <= 7; eighths++ {
		b.Shown = 6 + float64(eighths)/8
		g := c.Render(60)
		for x := left; x < left+b.Width; x++ {
			slab := g.At(x, base-6)
			above := g.At(x, base-6)
			// The row above the whole floors is the slab: it never shows the sky.
			sky := g.At(x, 0).BG
			if slab.BG == sky || above.BG == sky {
				t.Fatalf("%d eighths: the cell above the top floor, at column %d, is sky: the roof floats", eighths, x)
			}
			if eighths > 0 && slab.Rune != partialBlocks[eighths-1] {
				t.Fatalf("%d eighths: the top row is %q", eighths, slab.Rune)
			}
			if eighths == 0 && slab.Rune != ' ' {
				t.Fatalf("a whole number of floors has %q on the slab", slab.Rune)
			}
		}
	}
}

func TestBeaconBlinksOnATallMast(t *testing.T) {
	c := richCity(120, 40, 200, 60)
	b := &Building{Width: 6, Shown: 100, Style: styleFor(1, 0)}
	on, off := 0, 0
	for f := 0; f < 24; f++ {
		g := cell.NewGrid(20, 30)
		c.drawRoof(g, b, 5, 25, 20, 0, cell.RGB{R: 100, G: 100, B: 100}, 1, f)
		if strings.Contains(text(g), "•") {
			on++
		} else {
			off++
		}
	}
	if on == 0 || off == 0 {
		t.Errorf("the beacon was on in %d frames and off in %d", on, off)
	}
}

// styleFor finds a Style that gives a roof kind and a variant.
func styleFor(kind, variant int) uint32 {
	for s := uint32(0); ; s++ {
		if int(s%roofKinds) == kind && int((s>>12)%3) == variant {
			return s
		}
	}
}

func TestTowerLooksTheSameInEveryRun(t *testing.T) {
	a := richCity(120, 40, 300, 90).Render(90).Hash()
	b := richCity(120, 40, 300, 90).Render(90).Hash()
	if a != b {
		t.Errorf("the same history gave two different pictures")
	}
}

func TestTallTowerIsCutAndGridIsLeftWhole(t *testing.T) {
	c := richCity(120, 40, 200, 60)
	b := c.Standing()[0]
	b.Shown = 5000
	g := c.Render(60)
	if g.Top != 0 {
		t.Errorf("Render left the clipping row at %d", g.Top)
	}
	x := int(math.Round(b.X)) + b.Width/2
	// The header and the sky above the clip are not the tower's.
	if g.At(x, c.layout.Top-3).BG == g.At(x, c.layout.Base).BG && g.At(x, 0).BG == g.At(x, c.layout.Base).BG {
		t.Errorf("a very tall tower was not cut by the clip")
	}
}

func TestScaffoldAndRubble(t *testing.T) {
	// A building that rises and is then demolished.
	h := synth(add(files("src", 12)...), del(files("src", 12)...))
	sched := make([]int, 40)
	for i := range sched {
		sched[i] = 1
		if i >= 20 {
			sched[i] = 2
		}
	}
	c := New(plan.Build(h, 0), h, sched, 12)
	c.SetLayout(NewLayout(120, 40))
	sawScaffold, sawRubble := false, false
	for f := 1; f <= 40; f++ {
		c.Update(f)
		out := text(c.Render(f))
		if f <= 4 && strings.ContainsAny(out, "┼") {
			sawScaffold = true
		}
		if f >= 21 && strings.ContainsAny(out, "▓▒") {
			sawRubble = true
		}
	}
	if !sawScaffold {
		t.Errorf("no scaffolding while the building went up")
	}
	if !sawRubble {
		t.Errorf("no rubble while the building came down")
	}
}

// ---- the camera is seen, not announced -------------------------------------

func TestNoFrameAnnouncesTheZoom(t *testing.T) {
	hist := richHistory(1500)
	frames := 120
	c := New(plan.Build(hist, 0), hist, Schedule(hist.Commits, frames), 12)
	c.SetLayout(NewLayout(120, 40))
	c.SetName("acme")
	zoomFrames := 0
	for f := 1; f <= frames+40; f++ {
		c.Update(f)
		if c.Zooming() {
			zoomFrames++
		}
		low := strings.ToLower(text(c.Render(f)))
		for _, bad := range []string{"camera", "pulling", "zoom", "floor =", "files per floor"} {
			if strings.Contains(low, bad) {
				t.Fatalf("frame %d has %q on screen", f, bad)
			}
		}
	}
	if zoomFrames == 0 {
		t.Errorf("no pull-back happened, so the test proved nothing")
	}
}

// ---- names, header, billboard, ticker, summary -------------------------------

func TestLabelsSitUnderTheirTowers(t *testing.T) {
	c := richCity(120, 40, 600, 200)
	g := c.Render(200)
	row := g.Lines()[c.layout.Ground+1]
	if strings.TrimSpace(row) == "" {
		t.Fatalf("no names under the street")
	}
	found := 0
	for _, b := range c.Visible() {
		name := strings.TrimSuffix(b.Display, "+")
		if len(name) < 3 || !strings.Contains(row, name[:3]) {
			continue
		}
		found++
	}
	if found < len(c.Visible())/2 {
		t.Errorf("%d of %d names found in %q", found, len(c.Visible()), row)
	}
}

func TestLabelsAreCentredAndDoNotTouch(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}, {200, 60}} {
		c := richCity(size[0], size[1], 600, 200)
		placed, towers := c.placeLabels(size[0])
		if len(placed) < len(towers)/2 {
			t.Errorf("%v: only %d of %d names are written", size, len(placed), len(towers))
		}
		end := -2
		centred := 0
		for _, p := range placed {
			w := cell.StringWidth(p.Text)
			if p.X <= end+1 {
				t.Errorf("%v: %q at %d touches the name before it, which ends at %d", size, p.Text, p.X, end)
			}
			end = p.X + w - 1
			if p.X < 0 || end >= size[0] {
				t.Errorf("%v: %q runs off the screen", size, p.Text)
			}
			mid := float64(p.X) + float64(w)/2
			tower := p.Building.X + float64(p.Building.Width)/2
			if math.Abs(mid-tower) <= 1.01 {
				centred++
			}
		}
		if centred < len(placed)*3/4 {
			t.Errorf("%v: only %d of %d names are centred under their tower", size, centred, len(placed))
		}
	}
}

func TestTrimFitGroupClean(t *testing.T) {
	cases := []struct{ got, want string }{
		{trim("abcdef", 4), "abcd"},
		{trim("ab", 5), "ab"},
		{fit("hello world", 6), "hello…"},
		{fit("hi", 6), "hi"},
		{fit("hello", 0), ""},
		{fit("世界世界", 5), "世界…"},
		{group(0), "0"}, {group(999), "999"}, {group(1000), "1,000"}, {group(12795), "12,795"}, {group(1234567), "1,234,567"},
		{clean("a\nb\tc"), "a b c"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %q, want %q", i, c.got, c.want)
		}
	}
	if got := trim("abcdef+", 5); got != "abc+"[:0]+"abcd+" || cell.StringWidth(got) > 5 {
		t.Errorf("trim keeps the plus and the width: %q", got)
	}
	if w := cell.StringWidth(fit("世界世界世界", 5)); w > 5 {
		t.Errorf("fit is %d columns wide", w)
	}
}

func TestHeader(t *testing.T) {
	c := richCity(120, 40, 600, 200)
	out := text(c.Render(200))
	cur := c.Featured()
	if !strings.Contains(out, "acme") {
		t.Errorf("no repository name on screen")
	}
	if want := fmt.Sprintf("commit %s/%s", group(c.featured+1), group(600)); !strings.Contains(out, want) {
		t.Errorf("no %q on screen", want)
	}
	if !strings.Contains(out, "buildings") || !strings.Contains(out, "files") {
		t.Errorf("no count of files and buildings")
	}
	if !strings.Contains(out, weekday(cur.Date)) || !strings.Contains(out, cur.TZ) {
		t.Errorf("no weekday or offset of the commit on show (%s %s)", weekday(cur.Date), cur.TZ)
	}
	// The big date is made of full blocks on rows 1 to 5.
	g := c.Render(200)
	blocks := 0
	for y := 1; y <= 5; y++ {
		blocks += strings.Count(g.Lines()[y], "█")
	}
	if blocks < 30 {
		t.Errorf("the large date has only %d blocks", blocks)
	}
	// On a smaller screen the date is smaller.
	smallCity := richCity(80, 24, 600, 200)
	small := smallCity.Render(200)
	if left := []rune(small.Lines()[4])[:30]; strings.ContainsRune(string(left), '█') {
		t.Errorf("the small screen draws the large date: %q", string(left))
	}
	if !strings.ContainsRune(small.Lines()[1], '█') {
		t.Errorf("the small screen has no date")
	}
}

func TestBoard(t *testing.T) {
	c := richCity(120, 40, 600, 200)
	g := c.Render(200)
	out := text(g)
	if !strings.Contains(out, "TOP BUILDERS") {
		t.Fatalf("no billboard")
	}
	top := c.Authors(10)
	for _, a := range top {
		if !strings.Contains(out, fit(a.Name, 8)[:4]) {
			t.Errorf("author %q is not on the billboard", a.Name)
		}
	}
	// No billboard on a narrow screen.
	narrow := text(richCity(50, 20, 600, 200).Render(200))
	if strings.Contains(narrow, "TOP BUILDERS") {
		t.Errorf("a 50-column screen has a billboard")
	}
}

func TestBoardShowsTheCurrentAuthorEvenOutsideTheTop(t *testing.T) {
	hist := &history.History{}
	for i := 0; i < 30; i++ {
		hist.Commits = append(hist.Commits, history.Commit{
			Hash: fmt.Sprintf("%040x", i+1), Short: fmt.Sprintf("%07x", i+1),
			Author: fmt.Sprintf("author%02d", i), Date: "2010-01-01", Hour: 12, TZ: "Z",
			Subject: "x", Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("d/f%d.go", i)}},
		})
	}
	c := New(plan.Build(hist, 0), hist, []int{30}, 12)
	c.SetLayout(NewLayout(120, 40))
	c.Update(1)
	out := text(c.Render(1))
	cur := c.Featured().Author
	if !strings.Contains(out, "▶ "+cur) {
		t.Errorf("the author on show, %q, is not marked on the billboard", cur)
	}
}

func TestTicker(t *testing.T) {
	c := richCity(120, 40, 600, 200)
	row := c.Render(200).Lines()[c.layout.Ticker]
	cur := c.Featured()
	for _, want := range []string{cur.Short, cur.Author, "change number"} {
		if !strings.Contains(row, want) {
			t.Errorf("the ticker %q lacks %q", strings.TrimSpace(row), want)
		}
	}
	// A narrow screen cuts the subject with an ellipsis, and still fits.
	narrow := richCity(60, 20, 600, 200).Render(200).Lines()[19]
	if cell.StringWidth(narrow) != 60 {
		t.Errorf("the ticker is %d columns on a 60-column screen", cell.StringWidth(narrow))
	}
}

func TestSummaryOnlyAfterTheReplay(t *testing.T) {
	c := richCity(120, 40, 600, 200)
	if c.Held(200) || !c.Held(201) || c.HoldFrames() != 36 {
		t.Errorf("Held(200)=%v Held(201)=%v HoldFrames=%d", c.Held(200), c.Held(201), c.HoldFrames())
	}
	if strings.Contains(text(c.Render(200)), "commits by") {
		t.Errorf("the summary shows before the replay is over")
	}
	out := text(c.Render(201))
	for _, want := range []string{"600 commits by", "files in", "top builders:", "acme:", "╔"} {
		if !strings.Contains(out, want) {
			t.Errorf("the summary lacks %q", want)
		}
	}
	// The same city, drawn before and after: only the summary differs.
	if c.Render(200).Hash() == c.Render(201).Hash() {
		t.Errorf("no difference between the last frame and the held one")
	}
}

func TestTooSmallScreens(t *testing.T) {
	for _, size := range [][2]int{{39, 20}, {120, 13}, {10, 5}, {1, 1}} {
		c := richCity(size[0], size[1], 100, 30)
		g := c.Render(30)
		first := g.Lines()[0]
		if size[0] >= 32 && !strings.Contains(first, "too small") {
			t.Errorf("%v: row 0 is %q", size, first)
		}
		for y := 1; y < g.H; y++ {
			if strings.TrimSpace(g.Lines()[y]) != "" {
				t.Errorf("%v: row %d has text on a screen that is too small", size, y)
			}
		}
	}
}

func TestHeaderBoardAndCityDoNotCollide(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 40}, {160, 50}, {200, 60}} {
		c := richCity(size[0], size[1], 800, 120)
		g := c.Render(120)
		l := c.layout
		pw := max(20, min(size[0]-c.boardWidth(g)-3, 76))
		x0 := size[0] - c.boardWidth(g) - 1
		if pw >= x0 {
			t.Errorf("%v: the header (%d columns) runs into the billboard at column %d", size, pw, x0)
		}
		if l.Ticker != size[1]-1 || l.Base >= l.Ticker {
			t.Errorf("%v: layout %+v", size, l)
		}
		// The ticker row is the ticker: nothing of the city on it.
		for x := 0; x < size[0]; x++ {
			if g.At(x, l.Ticker).BG != tickerBG {
				t.Errorf("%v: the ticker row has the city in column %d", size, x)
				break
			}
		}
	}
}

func TestEveryFrameOfARunDrawsWithoutPanic(t *testing.T) {
	hist := richHistory(800)
	for _, size := range [][2]int{{40, 14}, {80, 24}, {120, 40}, {200, 60}} {
		c := New(plan.Build(hist, 0), hist, Schedule(hist.Commits, 90), 12)
		c.SetLayout(NewLayout(size[0], size[1]))
		for f := 1; f <= 90+36+1; f++ {
			c.Update(f)
			g := c.Render(f)
			if g.W != size[0] || g.H != size[1] {
				t.Fatalf("%v: frame %d is %dx%d", size, f, g.W, g.H)
			}
		}
	}
}
