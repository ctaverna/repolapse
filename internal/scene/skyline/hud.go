package skyline

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
)

// Colours of the text on the picture.
var (
	panel      = cell.RGB{R: 8, G: 10, B: 26}
	ink        = cell.RGB{R: 244, G: 244, B: 255}
	dimInk     = cell.RGB{R: 178, G: 188, B: 222}
	accent     = cell.RGB{R: 255, G: 200, B: 60}
	boardEdge  = cell.RGB{R: 120, G: 110, B: 90}
	boardPanel = cell.RGB{R: 16, G: 16, B: 24}
	tickerBG   = cell.RGB{R: 8, G: 8, B: 14}
	hash       = cell.RGB{R: 255, G: 200, B: 60}
	subject    = cell.RGB{R: 225, G: 225, B: 230}
	upNews     = cell.RGB{R: 255, G: 205, B: 70}
	downNews   = cell.RGB{R: 255, G: 120, B: 95}
	buildLabel = cell.RGB{R: 250, G: 200, B: 50}
	demoLabel  = cell.RGB{R: 240, G: 96, B: 76}
	white      = cell.RGB{R: 255, G: 255, B: 255}
	greyNum    = cell.RGB{R: 190, G: 190, B: 200}
	summaryBG  = cell.RGB{R: 14, G: 14, B: 22}
)

const (
	// minWidth and minHeight: below this the picture is only a message.
	minWidth, minHeight = 40, 14
	// minBoardScreen: on a screen narrower than this there is no billboard.
	minBoardScreen = 60
	// glassAlpha is how much the dark panel behind the header hides the sky.
	glassAlpha = 0.74
	// newsSeconds is how long news of a building going up or coming down
	// stays on screen.
	newsSeconds = 2.5
	// holdSeconds is how long the last frame stays when the player is done,
	// and summaryHoldSeconds how long when the summary is on it, long enough
	// to be read. The player and Render must agree on it.
	holdSeconds        = 3
	summaryHoldSeconds = 12
)

// Held reports whether a frame is one of the frames after the replay, which
// show the summary.
func (c *City) Held(frame int) bool { return len(c.schedule) > 0 && frame > len(c.schedule) }

// HoldFrames is the number of frames the last picture stays on screen.
func (c *City) HoldFrames() int {
	if c.hud.Has(Summary) {
		return summaryHoldSeconds * c.fps
	}
	return holdSeconds * c.fps
}

// SetName tells the city what the repository is called, for the header and
// the summary.
func (c *City) SetName(name string) { c.name = name }

// SetSize tells the city the size of the screen in cells.
func (c *City) SetSize(w, h int) { c.SetLayout(NewLayout(w, h)) }

// Summary is the line that says what the replay showed, for a history called
// name: it is printed when the terminal replay ends, and read out by the web
// player.
func (c *City) Summary(name string) string {
	return Clean(name) + ": " + group(c.Total()) + " commits, " + group(len(c.Authors(0))) +
		" authors, " + group(c.FileCount()) + " files in " + fmt.Sprint(len(c.Standing())) + " buildings."
}

// drawHUD draws everything that is text: the header, the names under the
// towers, the billboard, the ticker and, after the replay, the summary.
func (c *City) drawHUD(g *cell.Grid, frame int) {
	c.drawLabels(g, frame)
	c.drawHeader(g, frame)
	c.drawCalendar(g)
	c.drawBoard(g)
	c.drawTicker(g)
	if c.Held(frame) && c.hud.Has(Summary) {
		c.drawSummary(g)
	}
}

// tooSmall draws the message that stands for the picture on a screen that is
// too small for it.
func tooSmall(g *cell.Grid) {
	g.Text(0, 0, fit("terminal too small for the city", max(1, g.W-1)), white, nil)
}

// ---- names under the towers --------------------------------------------

func (c *City) labelColor(b *Building, frame int) cell.RGB {
	col := cell.Scale(districtColor(b.District), 2.0)
	switch {
	case b.State == Build:
		return buildLabel
	case b.State == Demo:
		return demoLabel
	case frame-b.TouchFrame < c.fadeFrames && b.TouchFrame > 0:
		return cell.Lerp(b.Touch, col, float64(frame-b.TouchFrame)/float64(c.fadeFrames))
	}
	return col
}

type label struct {
	b      *Building
	center float64
	full   string
	text   string
}

// placedLabel is a name and where it is written.
type placedLabel struct {
	Building *Building
	X        int
	Text     string
}

// placeLabels decides which names are written under the towers, and where:
// each centred under its tower, shortened to fit, and never touching the
// next. A name that would touch the one before it is left out.
func (c *City) placeLabels(width int) (placed []placedLabel, towers []*Building) {
	for _, b := range c.Visible() {
		if b.HasX {
			towers = append(towers, b)
		}
	}
	sort.SliceStable(towers, func(i, j int) bool { return towers[i].X < towers[j].X })
	if len(towers) == 0 {
		return nil, nil
	}

	short := max(2, int(c.slot)-1)
	items := make([]label, len(towers))
	for i, b := range towers {
		full := clean(b.Display)
		items[i] = label{b, b.X + float64(b.Width)/2, full, trim(full, short)}
	}
	span := func(center float64, s string) (int, int) {
		w := cell.StringWidth(s)
		x := int(math.Round(center - float64(w)/2))
		x = max(0, min(width-w, x))
		return x, x + w - 1
	}
	spans := make([][2]int, len(items))
	for i, it := range items {
		spans[i][0], spans[i][1] = span(it.center, it.text)
	}
	// A building whose neighbours leave room for its whole name gets it.
	for i, it := range items {
		if it.text == it.full {
			continue
		}
		for _, cand := range []string{it.full, trim(it.full, short+2), trim(it.full, short+1)} {
			if cell.StringWidth(cand) <= cell.StringWidth(it.text) {
				continue
			}
			x0, x1 := span(it.center, cand)
			if (i == 0 || x0 > spans[i-1][1]+1) && (i == len(items)-1 || x1 < spans[i+1][0]-1) {
				items[i].text, spans[i] = cand, [2]int{x0, x1}
				break
			}
		}
	}
	lastEnd := -2
	for i, it := range items {
		if spans[i][0] <= lastEnd+1 {
			continue
		}
		placed = append(placed, placedLabel{it.b, spans[i][0], it.text})
		lastEnd = spans[i][1]
	}
	return placed, towers
}

// drawLabels writes the name of each tower under it, and brackets the
// buildings of a district.
func (c *City) drawLabels(g *cell.Grid, frame int) {
	l := c.layout
	placed, vis := c.placeLabels(g.W)
	for _, p := range placed {
		g.Text(p.X, l.Ground+l.Street, p.Text, c.labelColor(p.Building, frame), nil)
	}
	if len(vis) == 0 || l.LabelRows < 2 {
		return
	}
	y := l.Ground + l.Street + 1
	for i := 0; i < len(vis); {
		j := i
		for j+1 < len(vis) && vis[j+1].District == vis[i].District {
			j++
		}
		d := vis[i].District
		if d != "suburbs" {
			c.drawDistrict(g, y, vis[i:j+1], d)
		}
		i = j + 1
	}
}

// drawDistrict draws the bracket under the buildings of one district.
func (c *City) drawDistrict(g *cell.Grid, y int, bs []*Building, d string) {
	first, last := bs[0], bs[len(bs)-1]
	x0 := int(math.Round(first.X))
	x1 := int(math.Round(last.X)) + last.Width - 1
	col := cell.Scale(districtColor(d), 1.6)
	name := clean(d)
	if len(bs) == 1 {
		if name != strings.TrimSuffix(clean(first.Display), "+") && cell.StringWidth(name) <= x1-x0+2 {
			g.Text(int(math.Round(float64(x0+x1-cell.StringWidth(name)+1)/2)), y, name, cell.Scale(col, 0.8), nil)
		}
		return
	}
	w := x1 - x0 + 1
	if w < 2 {
		return
	}
	line := []rune(strings.Repeat("─", w))
	line[0], line[w-1] = '└', '┘'
	g.Text(x0, y, string(line), cell.Scale(col, 0.7), nil)
	lab := fit(name, w)
	if cell.StringWidth(lab)+2 <= w-2 {
		lab = " " + lab + " "
	}
	g.Text(x0+(w-cell.StringWidth(lab))/2, y, lab, col, nil)
}

// ---- header ----------------------------------------------------------------

// glass darkens a rectangle and clears what was drawn in it (stars), so that
// text on it reads the same against a night sky and a noon sky.
func glass(g *cell.Grid, x0, y0, w, h int) {
	for y := max(0, y0); y < min(g.H, y0+h); y++ {
		for x := max(0, x0); x < min(g.W, x0+w); x++ {
			c := g.At(x, y)
			c.BG = cell.Lerp(c.BG, panel, glassAlpha)
			c.FG = cell.Lerp(c.FG, panel, glassAlpha)
			c.Rune = ' '

		}
	}
}

// drawHeader writes, on three rows: the name of the repository and the commit
// count; the date, the clock and the size of the city; and the news. It never
// says anything about the camera: the zoom is to be seen, not read.
func (c *City) drawHeader(g *cell.Grid, frame int) {
	if c.layout.Header == 0 && !c.layout.Legacy {
		return
	}
	pw := max(20, min(g.W-c.rightWidth(g)-3, 76))
	if c.layout.Header > 1 {
		glass(g, 0, 0, pw, c.layout.Header)
	}

	cur := c.Featured()
	n := 0
	if c.featured >= 0 {
		n = c.featured + 1
	}
	x := g.Text(2, 0, "repolapse", accent, nil)
	x = g.Text(x, 0, " · "+clean(c.name), ink, nil)
	g.Text(x+2, 0, fmt.Sprintf("commit %s/%s", group(n), group(c.Total())), dimInk, nil)
	if c.layout.Header == 1 {
		return
	}

	date := "----------"
	if cur != nil {
		date = cur.Date
	}
	x = g.Text(2, 1, date, white, nil)
	if cur != nil {
		clock := fmt.Sprintf("%s · %s %02d:%02d %s", month(cur.Date), weekday(cur.Date), int(cur.Hour), int(math.Round((cur.Hour-math.Floor(cur.Hour))*60))%60, cur.TZ)
		x = g.Text(x+2, 1, strings.TrimSpace(clock), dimInk, nil)
	}
	g.Text(x+3, 1, fit(fmt.Sprintf("%s files · %d buildings", group(c.FileCount()), len(c.Standing())), max(0, pw-x-5)), dimInk, nil)

	c.drawNews(g, frame, pw)
}

// month is the name of the month of a date such as "2005-06-15".
func month(date string) string {
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Month().String()
	}
	return ""
}

func weekday(date string) string {
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Weekday().String()[:3]
	}
	return ""
}

// drawNews tells which buildings are going up or coming down.
func (c *City) drawNews(g *cell.Grid, frame, pw int) {
	window := int(math.Round(newsSeconds * float64(c.fps)))
	var ups, downs []string
	for i := len(c.events) - 1; i >= 0; i-- {
		e := c.events[i]
		if frame-e.Frame > window {
			break
		}
		b := c.buildings[e.Building]
		name := strings.TrimSuffix(clean(b.Display), "+")
		if b.District != "suburbs" && b.District != name {
			name = b.District + "/" + name
		}
		if e.Kind == GoingUp {
			ups = append(ups, name)
		} else {
			downs = append(downs, name)
		}
	}
	y, x, maxX := c.layout.Header-1, 2, pw-2
	part := func(x int, sym, verb string, names []string, col cell.RGB) int {
		names = oldestFirstUnique(names)
		if len(names) == 0 || maxX-x < 14 {
			return x
		}
		s := sym + " " + verb + ": " + strings.Join(names[:min(3, len(names))], ", ")
		if len(names) > 3 {
			s += fmt.Sprintf(" +%d", len(names)-3)
		}
		return g.Text(x, y, fit(s, max(0, maxX-x)), col, nil) + 3
	}
	x = part(x, "▲", "going up", ups, upNews)
	part(x, "▼", "coming down", downs, downNews)
}

// oldestFirstUnique turns a newest-first list into an oldest-first one
// without repeats.
func oldestFirstUnique(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for i := len(in) - 1; i >= 0; i-- {
		if !seen[in[i]] {
			seen[in[i]] = true
			out = append(out, in[i])
		}
	}
	return out
}

// ---- billboard -------------------------------------------------------------

// rightWidth is the width of what stands at the top right, beside the header:
// the billboard, or the calendar when it has taken its place.
func (c *City) rightWidth(g *cell.Grid) int {
	if bw := c.boardWidth(g); bw > 0 {
		return bw
	}
	if l := c.layout; l.Calendar != CalNone && l.CalRight {
		return l.CalBW + 1
	}
	return 0
}

// boardWidth is the width of the billboard, or 0 when the screen is too
// narrow to have one.
func (c *City) boardWidth(g *cell.Grid) int {
	if g.W < minBoardScreen || c.layout.BoardN < 1 {
		return 0
	}
	return min(c.layout.BoardW, g.W-4)
}

// drawBoard lists the busiest authors, and the author of the commit on show
// even when not among them.
func (c *City) drawBoard(g *cell.Grid) {
	bw := c.boardWidth(g)
	if bw == 0 {
		return
	}
	cur := ""
	if f := c.Featured(); f != nil {
		cur = f.Author
	}
	DrawBoard(g, g.W-bw-1, 0, c.layout.BoardN, bw, "TOP BUILDERS", c.Authors(c.layout.BoardN), c.Color, cur, c.counts[cur])
}

// DrawBoard draws a billboard of authors at x0, y0: bw columns, n rows of
// authors in a frame with a title. The author cur, if any, is marked; when
// cur is not among them, a row under the frame names them with their count.
func DrawBoard(g *cell.Grid, x0, y0, n, bw int, title string, authors []Author, color func(string) cell.RGB, cur string, curCommits int) {
	g.Fill(x0, y0, bw, n+2, boardPanel)
	g.Text(x0, y0, "┌"+strings.Repeat("─", bw-2)+"┐", boardEdge, nil)
	g.Text(x0+2, y0, " "+title+" ", accent, nil)
	for r := 1; r <= n; r++ {
		g.Put(x0, y0+r, '│', boardEdge, nil)
		g.Put(x0+bw-1, y0+r, '│', boardEdge, nil)
	}
	g.Text(x0, y0+n+1, "└"+strings.Repeat("─", bw-2)+"┘", boardEdge, nil)

	shown := false
	for i, a := range authors {
		if i >= n {
			break
		}
		y := y0 + 1 + i
		col := color(a.Name)
		num := group(a.Commits)
		nameW := bw - 7 - len(num)
		if a.Name == cur {
			shown = true
			g.Fill(x0+1, y, bw-2, 1, cell.Scale(col, 0.45))
			g.Text(x0+1, y, "▶", white, nil)
			g.Text(x0+2, y, "█", col, nil)
			g.Text(x0+4, y, fit(clean(a.Name), nameW), white, nil)
			g.Text(x0+bw-2-len(num), y, num, white, nil)
		} else {
			g.Text(x0+2, y, "█", col, nil)
			g.Text(x0+4, y, fit(clean(a.Name), nameW), cell.Scale(col, 0.95), nil)
			g.Text(x0+bw-2-len(num), y, num, greyNum, nil)
		}
	}
	if cur != "" && !shown {
		g.Fill(x0, y0+n+2, bw, 1, boardPanel)
		s := fmt.Sprintf("▶ %s (%s)", clean(cur), group(curCommits))
		g.Text(x0+1, y0+n+2, fit(s, bw-2), color(cur), nil)
	}
}

// ---- ticker ----------------------------------------------------------------

// drawTicker writes the commit on show on the last row.
func (c *City) drawTicker(g *cell.Grid) {
	y := c.layout.Ticker
	if y < 0 {
		return
	}
	g.Fill(0, y, g.W, 1, tickerBG)
	cur := c.Featured()
	if cur == nil {
		return
	}
	x := g.Text(1, y, cur.Short, hash, nil)
	x = g.Text(x+2, y, clean(cur.Author), c.Color(cur.Author), nil)
	g.Text(x+2, y, fit(clean(cur.Subject), max(0, g.W-x-3)), subject, nil)
}

// ---- summary ---------------------------------------------------------------

// drawSummary writes a panel over the last picture: what was replayed.
func (c *City) drawSummary(g *cell.Grid) {
	if len(c.commits) == 0 {
		return
	}
	first, last := c.commits[0], c.commits[len(c.commits)-1]
	var top []string
	for _, a := range c.Authors(3) {
		top = append(top, fmt.Sprintf("%s (%s)", a.Name, group(a.Commits)))
	}
	lines := []string{
		fmt.Sprintf("%s: %s → %s", clean(c.name), first.Date, last.Date),
		fmt.Sprintf("%s commits by %s authors", group(c.Total()), group(len(c.counts))),
		fmt.Sprintf("%s files in %d buildings", group(c.FileCount()), len(c.Standing())),
		"top builders: " + strings.Join(top, ", "),
	}
	w := 0
	for _, s := range lines {
		w = max(w, cell.StringWidth(s))
	}
	w = min(g.W-4, w+4)
	h := len(lines) + 2
	x0 := max(0, (g.W-w)/2)
	y0 := max(1, c.layout.Top-h/2+1)
	g.Fill(x0, y0, w, h, summaryBG)
	g.Text(x0, y0, "╔"+strings.Repeat("═", max(0, w-2))+"╗", accent, nil)
	g.Text(x0, y0+h-1, "╚"+strings.Repeat("═", max(0, w-2))+"╝", accent, nil)
	for i, s := range lines {
		g.Put(x0, y0+1+i, '║', accent, nil)
		g.Put(x0+w-1, y0+1+i, '║', accent, nil)
		col := cell.RGB{R: 210, G: 210, B: 220}
		if i == 0 {
			col = white
		}
		g.Text(x0+2, y0+1+i, fit(clean(s), w-4), col, nil)
	}
}
