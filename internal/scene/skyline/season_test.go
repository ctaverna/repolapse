package skyline

import (
	"math"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

func TestWeightsAddUpToOneAndPeakInTheirSeason(t *testing.T) {
	for d := 0.0; d < 365; d += 3 {
		w := weightsAt(d)
		if sum := w.Spring + w.Summer + w.Autumn + w.Winter; math.Abs(sum-1) > 1e-9 {
			t.Fatalf("day %v: weights add up to %v", d, sum)
		}
	}
	for _, c := range []struct {
		day  float64
		pick func(Weights) float64
		name string
	}{
		{springPeak, func(w Weights) float64 { return w.Spring }, "spring"},
		{summerPeak, func(w Weights) float64 { return w.Summer }, "summer"},
		{autumnPeak, func(w Weights) float64 { return w.Autumn }, "autumn"},
		{winterPeak, func(w Weights) float64 { return w.Winter }, "winter"},
		{360, func(w Weights) float64 { return w.Winter }, "winter at the year end"},
	} {
		if got := c.pick(weightsAt(c.day)); got < 0.8 {
			t.Errorf("%s: weight %v on day %v, want most of it", c.name, got, c.day)
		}
	}
}

func TestDayOfAndYearDistance(t *testing.T) {
	if d, ok := dayOf("2005-01-01"); !ok || d != 0 {
		t.Errorf("1 January is day %v %v", d, ok)
	}
	if _, ok := dayOf("garbage"); ok {
		t.Errorf("garbage is a date")
	}
	if got := yearDist(360, 5); got != 10 {
		t.Errorf("360 to 5 is %v days, want 10 across the year end", got)
	}
	if got := yearDist(5, 360); got != -10 {
		t.Errorf("5 to 360 is %v days, want -10", got)
	}
}

// yearCity replays commits at the given dates, one per frame.
func yearCity(dates ...string) *City {
	var cs []history.Commit
	for _, d := range dates {
		cs = append(cs, history.Commit{Author: "a", Date: d, Hour: 12, Changes: []history.Change{{Status: 'A', Path: "d/f" + d + ".go"}}})
	}
	h := &history.History{Commits: cs}
	return New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)
}

func TestSeasonFollowsTheDateGraduallyAndAcrossTheYearEnd(t *testing.T) {
	c := yearCity("2005-12-28", "2006-01-12", "2006-07-20")
	if got := c.Season(); got.Summer != 1 {
		t.Errorf("before the first commit the season is %+v, want midsummer", got)
	}
	var prev float64
	for f := 1; f <= 3; f++ {
		c.Update(f)
		d := c.season.doy
		if f > 1 {
			if step := math.Abs(yearDist(prev, d)); step > seasonDays+1e-9 {
				t.Fatalf("frame %d: the season moved %v days, the limit is %v", f, step, seasonDays)
			}
		}
		prev = d
	}
	// Going from December to January moves forward by days, not back by a year.
	c = yearCity("2005-12-28", "2006-01-12")
	c.Update(1)
	c.Update(2)
	if d := c.season.doy; d > 20 && d < 340 {
		t.Errorf("crossing the year end went the long way: day %v", d)
	}
}

func TestParticlesFallOnlyOutsideSummer(t *testing.T) {
	cases := []struct {
		date string
		r    rune
	}{
		{"2005-04-20", '|'}, {"2005-07-19", 0}, {"2005-10-17", ','}, {"2005-01-15", '*'},
	}
	for _, tc := range cases {
		c := yearCity(tc.date)
		c.Update(1)
		wt := c.Season().weather()
		amount, r := wt.Amount, wt.Piece
		if tc.r == 0 {
			if amount != 0 {
				t.Errorf("%s: %v falls in summer", tc.date, amount)
			}
			continue
		}
		if amount <= 0 || r != tc.r {
			t.Errorf("%s: amount %v rune %q, want %q", tc.date, amount, r, tc.r)
		}
	}
}

func TestTreesChangeColourWithTheSeason(t *testing.T) {
	at := func(date string) Weights {
		c := yearCity(date)
		c.Update(1)
		return c.Season()
	}
	summer, autumn := at("2005-07-19").leafColor(0), at("2005-10-17").leafColor(0)
	if summer.G <= summer.R || autumn.R <= autumn.G {
		t.Errorf("summer %v should be green and autumn %v orange", summer, autumn)
	}
	if at("2005-07-19").leafCover() != 1 || at("2005-01-15").leafCover() != 0 {
		t.Errorf("trees should be full in summer and bare in winter")
	}
}

func TestSeasonalPictureIsDeterministicAndShowsWinter(t *testing.T) {
	a, b := yearCity("2005-01-15"), yearCity("2005-01-15")
	a.Update(1)
	b.Update(1)
	if a.Render(40).Hash() != b.Render(40).Hash() {
		t.Errorf("the same state and frame drew two pictures")
	}
	if a.Render(40).Hash() == a.Render(41).Hash() {
		t.Errorf("nothing falls between two frames of winter")
	}
	if !strings.Contains(strings.Join(a.Render(40).Lines(), "\n"), "January") {
		t.Errorf("the header does not say the month")
	}
}

func TestParseScenery(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Scenery
	}{
		{"all", AllScenery}, {"none", 0}, {"", 0}, {"trees", Trees},
		{"trees, traffic", Trees | Traffic}, {"WEATHER", Weather},
	} {
		if got, err := ParseScenery(tc.in); err != nil || got != tc.want {
			t.Errorf("%q: %v %v, want %v", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseScenery("trees,rain"); err == nil {
		t.Errorf("an unknown name was accepted")
	}
}

func TestAvenueSitsBetweenTheTowersAndTheStreet(t *testing.T) {
	if PlainLayout.Avenue != 0 {
		t.Errorf("the plain output has an avenue")
	}
	for _, tc := range []struct{ h, avenue int }{{20, 0}, {24, 2}, {29, 2}, {30, 3}, {50, 3}} {
		l := NewLayout(100, tc.h)
		if l.Avenue != tc.avenue || l.Base != l.Ground-1-tc.avenue {
			t.Errorf("height %d: avenue %d base %d ground %d", tc.h, l.Avenue, l.Base, l.Ground)
		}
	}
	// Without trees the towers stand on the street again, with more room.
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(100, 40))
	with := c.Layout()
	c.SetScenery(AllScenery &^ Trees)
	if c.Layout().Avenue != 0 || c.Layout().MaxFloors <= with.MaxFloors {
		t.Errorf("without trees: avenue %d, floors %d against %d", c.Layout().Avenue, c.Layout().MaxFloors, with.MaxFloors)
	}
	c.SetScenery(AllScenery)
	if c.Layout() != with {
		t.Errorf("trees back on did not give back the layout")
	}
}

func TestSceneryPartsCanBeLeftOut(t *testing.T) {
	treeRow := func(c *City) string { return c.Render(40).Lines()[c.layout.Ground-1] }
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(100, 40))
	c.Update(1)
	if !strings.Contains(treeRow(c), "█") {
		t.Errorf("no trunks in %q", treeRow(c))
	}
	c.SetScenery(0)
	c.Update(2)
	if c.Vehicles() != 1 {
		t.Fatalf("%d vehicles: traffic is state and goes on even when it is not drawn", c.Vehicles())
	}
	row := c.Render(40).Lines()[c.layout.Ground]
	if strings.ContainsAny(row, "▄▗▖▟▙") {
		t.Errorf("vehicles drawn with traffic off: %q", row)
	}
}

func TestSummerIsClearAndTheOtherSeasonsHaveClouds(t *testing.T) {
	at := func(date string) Forecast {
		c := yearCity(date)
		c.Update(1)
		return c.Season().weather()
	}
	if w := at("2005-07-19"); w.Amount != 0 || w.Clouds != 0 {
		t.Errorf("summer: %+v, want a clear sky", w)
	}
	// Early June is still summer to the eye: nothing falls yet.
	if w := at("2005-06-10"); w.Amount != 0 {
		t.Errorf("early June: %+v", w)
	}
	for _, d := range []string{"2005-04-20", "2005-10-17", "2005-01-15"} {
		if w := at(d); w.Amount <= 0 || w.Clouds <= 0 {
			t.Errorf("%s: %+v, want weather and clouds", d, w)
		}
	}
	if winter, autumn := at("2005-01-15"), at("2005-10-17"); winter.Clouds < autumn.Clouds {
		t.Errorf("winter has fewer clouds (%v) than autumn (%v)", winter.Clouds, autumn.Clouds)
	}
}

func TestSeasonJumpsAcrossALongGapButNotForOneOddDate(t *testing.T) {
	// A few commits far apart: August, then January for good. The season goes
	// to January at once and does not run through autumn with snow ahead of
	// the date.
	c := yearCity("2005-08-10", "2006-01-15", "2006-01-16", "2006-01-17", "2006-01-18")
	for f := 1; f <= 5; f++ {
		c.Update(f)
	}
	if got := c.season.doy; math.Abs(yearDist(got, 16)) > seasonDays {
		t.Errorf("after the jump the season is at day %v, want about 16", got)
	}
	// One commit with an old date in the middle of a run in January (a
	// rebase) does not turn the season.
	c = yearCity("2006-01-14", "2006-01-15", "2005-08-10", "2006-01-16", "2006-01-17")
	for f := 1; f <= 5; f++ {
		c.Update(f)
		if d := math.Abs(yearDist(c.season.doy, 15)); d > 20 {
			t.Fatalf("frame %d: an odd date moved the season to day %v", f, c.season.doy)
		}
	}
}

func TestNothingFallsOverTheClouds(t *testing.T) {
	c := yearCity("2005-01-15")
	c.SetLayout(NewLayout(120, 40))
	c.Update(1)
	for f := 1; f < 400; f += 7 {
		g := c.Render(f)
		for _, b := range c.cloudBoxes(g.W, f) {
			for y := b.y; y < b.y+2; y++ {
				for x := b.x; x < b.x+b.n; x++ {
					if cl := g.At(x, y); cl != nil && cl.Rune == '*' {
						t.Fatalf("frame %d: snow over a cloud at %d,%d", f, x, y)
					}
				}
			}
		}
	}
}

func TestAvenueHasNoGapBetweenPavementAndLawn(t *testing.T) {
	for _, h := range []int{24, 30, 40} {
		c := yearCity("2005-07-19")
		c.SetLayout(NewLayout(100, h))
		c.Update(1)
		g := c.Render(30)
		l := c.layout
		// Every row of the avenue has the same background all along, and it
		// is not the sky's.
		for y := l.Base + 1; y < l.Ground; y++ {
			if y == l.Base+1 && l.Avenue == 0 {
				continue
			}
			if got, sky := g.At(0, y).BG, g.At(0, 0).BG; got == sky {
				t.Errorf("height %d: row %d of the avenue shows the sky", h, y)
			}
		}
	}
}

func TestLeavesFallOnlyNearTheTrees(t *testing.T) {
	c := yearCity("2005-10-17")
	c.SetLayout(NewLayout(120, 40))
	c.Update(1)
	l := c.layout
	for f := 1; f < 300; f += 3 {
		for y, line := range c.Render(f).Lines() {
			if y >= l.Base-3 || y < l.TopArea+1 {
				continue
			}
			// Above the lowest floors, in the sky and among the towers, there
			// are no leaves.
			if strings.Contains(line, ",") && !strings.ContainsAny(line, "│║") {
				t.Fatalf("frame %d: a leaf high up, row %d: %q", f, y, line)
			}
		}
	}
}

func TestParseHUDAndTheBoardCanBeLeftOut(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want HUD
	}{{"all", AllHUD}, {"none", 0}, {"board", Board}, {"summary", Summary}, {"board, summary", Board | Summary}, {"calendar", Calendar}} {
		if got, err := ParseHUD(tc.in); err != nil || got != tc.want {
			t.Errorf("%q: %v %v, want %v", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseHUD("clock"); err == nil {
		t.Errorf("an unknown panel was accepted")
	}
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(120, 40))
	with := c.Layout()
	c.Update(1)
	if !strings.Contains(strings.Join(c.Render(5).Lines(), "\n"), "TOP BUILDERS") {
		t.Errorf("no billboard by default")
	}
	c.SetHUD(0)
	if strings.Contains(strings.Join(c.Render(5).Lines(), "\n"), "TOP BUILDERS") {
		t.Errorf("the billboard is drawn with the board off")
	}
	if c.Layout().MaxFloors < with.MaxFloors {
		t.Errorf("without the board the towers have fewer floors: %d against %d", c.Layout().MaxFloors, with.MaxFloors)
	}
}

func TestPiecesOfWeatherKeepTheBackgroundOfWhatTheyFallOn(t *testing.T) {
	sky, leaf, piece := cell.RGB{R: 10, G: 20, B: 90}, cell.RGB{R: 40, G: 140, B: 60}, cell.RGB{R: 230, G: 120, B: 40}
	g := cell.NewGrid(6, 1)
	g.Fill(0, 0, 6, 1, sky)
	g.Put(1, 0, '█', leaf, nil) // a crown of leaves
	g.Put(2, 0, '▄', leaf, nil) // the top of a crown: no right background
	g.Put(3, 0, '|', leaf, nil) // a twig
	for x := 0; x < 5; x++ {
		putPiece(g, x, 0, ',', piece)
	}
	if c := g.At(0, 0); c.Rune != ',' || c.BG != sky {
		t.Errorf("on the sky: %q on %v", c.Rune, c.BG)
	}
	if c := g.At(1, 0); c.Rune != ',' || c.BG != leaf {
		t.Errorf("on a solid block the piece must sit on the colour of the block: %q on %v", c.Rune, c.BG)
	}
	for _, x := range []int{2, 3} {
		if c := g.At(x, 0); c.Rune == ',' {
			t.Errorf("a piece was drawn over a half block or a twig at %d", x)
		}
	}
}

func TestHeaderWithoutDetailsIsTheFirstRowAlone(t *testing.T) {
	if got, _ := ParseHUD("details"); got != Details {
		t.Fatalf("details parses as %v", got)
	}
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(120, 40))
	c.Update(1)
	c.SetHUD(DefaultHUD &^ Board &^ Calendar) // they would decide the top by themselves
	full := c.Layout()
	withPanel := c.Render(5)
	c.SetHUD(DefaultHUD &^ Board &^ Calendar &^ Details)
	l := c.Layout()
	if l.Header != 1 || full.Header != headerRows || l.Top >= full.Top {
		t.Fatalf("header %d against %d, top %d against %d", l.Header, full.Header, l.Top, full.Top)
	}
	g := c.Render(5)
	lines := g.Lines()
	if !strings.Contains(lines[0], "repolapse") || !strings.Contains(lines[0], "commit") {
		t.Errorf("no name on the first row: %q", lines[0])
	}
	if strings.Contains(strings.Join(lines[1:3], "\n"), "2005-07-19") {
		t.Errorf("the date is still there")
	}
	// No dark panel behind the name: the background is the sky's.
	if g.At(3, 0).BG != g.At(3, l.Header+1).BG && g.At(3, 0).BG == withPanel.At(3, 0).BG {
		t.Errorf("the first row still has the panel behind it")
	}
	if g.At(3, 0).BG == panel {
		t.Errorf("the first row is on the panel colour")
	}
}

func TestVehiclesKeepTheirLanesWithoutTrees(t *testing.T) {
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(100, 40))
	c.SetScenery(AllScenery &^ Trees)
	l := c.Layout()
	if l.Avenue != 0 || l.Street != 2 || l.Lane(1) == l.Lane(-1) {
		t.Errorf("without trees: avenue %d, street %d, lanes %d and %d", l.Avenue, l.Street, l.Lane(1), l.Lane(-1))
	}
}

func TestNoTrafficLeavesAThinPavementInsteadOfTheStreet(t *testing.T) {
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(100, 40))
	c.Update(1)
	withStreet := c.Layout()
	c.SetScenery(AllScenery &^ Traffic)
	l := c.Layout()
	if l.Street != 1 || withStreet.Street != 2 || l.MaxFloors <= withStreet.MaxFloors-1 {
		t.Errorf("street %d against %d, floors %d against %d", l.Street, withStreet.Street, l.MaxFloors, withStreet.MaxFloors)
	}
	g := c.Render(5)
	row := g.Lines()[l.Ground]
	if strings.ContainsAny(row, "▁─▄▗▖") {
		t.Errorf("lane marks or vehicles on the pavement: %q", row)
	}
	if g.At(5, l.Ground).BG == asphalt || g.At(5, l.Ground).BG == (cell.RGB{}) {
		t.Errorf("the strip is %v: asphalt or nothing", g.At(5, l.Ground).BG)
	}
}
