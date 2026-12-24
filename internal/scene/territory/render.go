package territory

import (
	"fmt"
	"math"
	"strings"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// Colours of the map.
var (
	background = cell.RGB{R: 12, G: 15, B: 22}
	floor      = cell.RGB{R: 22, G: 25, B: 32}
	labelBar   = cell.RGB{R: 34, G: 39, B: 52}
	labelInk   = cell.RGB{R: 236, G: 240, B: 246}
	countInk   = cell.RGB{R: 150, G: 160, B: 182}
	faded      = cell.RGB{R: 58, G: 64, B: 76}
	deadTile   = cell.RGB{R: 150, G: 44, B: 40}
	white      = cell.RGB{R: 255, G: 255, B: 255}
	headerBG   = cell.RGB{R: 27, G: 31, B: 43}
	accent     = cell.RGB{R: 255, G: 200, B: 60}
	ink        = cell.RGB{R: 236, G: 240, B: 246}
	dimInk     = cell.RGB{R: 170, G: 178, B: 198}
	summaryBG  = cell.RGB{R: 14, G: 14, B: 22}
)

const (
	// dullGrey and dullDark make the colour of a tile that has not been
	// touched for a long time: this share of grey, then this brightness.
	// With fadeDays of 180, a tile untouched for a year is mostly grey.
	dullGrey = 0.9
	dullDark = 0.6
	// flashAdded and flashChanged are how far toward white a tile goes when
	// its file is added or changed.
	flashAdded   = 1.0
	flashChanged = 0.8
	// tintShare is how much of its leading author's colour the label bar of
	// a territory takes at full vitality.
	tintShare = 0.35
	// minNameCut is the fewest columns a name is cut to; below that the
	// label shows the count alone.
	minNameCut = 5
)

// label is a text on a bar of whole cells, in rows of the map area.
type label struct {
	row, x, w int
	name      string
	count     string
	bar       cell.RGB
}

// canvas is the map area in pixels, two to a cell.
type canvas struct {
	w, h int
	pix  []cell.RGB
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, pix: make([]cell.RGB, w*h)}
	for i := range c.pix {
		c.pix[i] = background
	}
	return c
}

func (c *canvas) set(x, y int, col cell.RGB) {
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		c.pix[y*c.w+x] = col
	}
}

func (c *canvas) rect(x, y, w, h int, col cell.RGB) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			c.set(x+dx, y+dy, col)
		}
	}
}

// Render draws a frame. Frames after the last one show the last picture, with
// the summary when it is on.
func (m *Map) Render(frame int) *cell.Grid {
	g := cell.NewGrid(m.w, m.h)
	g.Fill(0, 0, m.w, m.h, background)
	pw, ph := m.pixels()
	cv := newCanvas(pw, ph)
	var labels []label
	if m.col != nil {
		labels = m.drawColony(cv, frame)
	} else {
		labels = m.drawBlocks(cv, frame)
	}
	top := m.top()
	for r := 0; r < ph/2; r++ {
		for x := 0; x < pw; x++ {
			up, down := cv.pix[2*r*pw+x], cv.pix[(2*r+1)*pw+x]
			if up == down {
				g.Put(x, top+r, ' ', up, &down)
			} else {
				g.Put(x, top+r, '▀', up, &down)
			}
		}
	}
	for _, l := range labels {
		bar := l.bar
		g.Fill(l.x, top+l.row, l.w, 1, bar)
		x := g.Text(l.x+1, top+l.row, l.name, labelInk, nil)
		if l.count != "" {
			if l.name != "" {
				x++
			}
			g.Text(x, top+l.row, l.count, countInk, nil)
		}
	}
	p := m.panelLayout()
	m.drawPanels(g, p)
	if m.tickerRows() > 0 {
		m.drawTicker(g)
	}
	if m.hud.Has(Header) {
		m.drawHeader(g, !p.board)
	}
	if m.held(frame) && m.hud.Has(Summary) {
		m.drawSummary(g)
	}
	return g
}

// tileColor is the colour of a tile at a frame: its author's colour, faded by
// the time since it was last touched, flashing after a touch; dark red for a
// little while after its file is deleted.
func (m *Map) tileColor(t *tile, frame int) cell.RGB {
	if t.dead > 0 {
		k := float64(frame-t.dead) / float64(m.deadFrames())
		return cell.Lerp(deadTile, floor, math.Min(1, math.Max(0, k)))
	}
	base := faded
	if t.author >= 0 {
		base = m.colors[t.author]
	}
	c := base
	if m.scenery.Has(Fade) {
		age := math.Max(0, m.day()-t.day)
		c = cell.Lerp(dull(base), base, math.Exp(-age/fadeDays))
	}
	if f, n := frame-t.frame, m.flashFrames(); m.scenery.Has(Flash) && t.frame > 0 && f >= 0 && f < n {
		amt := flashChanged
		if t.added {
			amt = flashAdded
		}
		if t.author >= 0 && m.grey[t.author] {
			// A highlight is on and the author is in grey: a flash that went
			// to white would make the background the brightest thing.
			amt = math.Min(amt, skyline.GreyFlash)
		}
		c = cell.Lerp(c, white, amt*(1-float64(f)/float64(n)))
	}
	return c
}

// dull is a colour as an old tile shows it: grey and darker, with a hint of
// its hue left.
func dull(c cell.RGB) cell.RGB {
	y := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	grey := cell.RGB{R: uint8(y), G: uint8(y), B: uint8(y)}
	return cell.Scale(cell.Lerp(c, grey, dullGrey), dullDark)
}

// pixelColor is the colour of a pixel that stands for several tiles: the one
// touched last among those alive, or a dead one if none is.
func (m *Map) pixelColor(ts []*tile, frame int) cell.RGB {
	var best *tile
	for _, t := range ts {
		if t.dead == 0 && (best == nil || t.touched > best.touched) {
			best = t
		}
	}
	if best == nil {
		best = ts[0]
	}
	return m.tileColor(best, frame)
}

// drawBlocks draws the blocks shape and returns its labels.
func (m *Map) drawBlocks(cv *canvas, frame int) []label {
	sz := m.size(m.level)
	per := sz.per
	var labels []label
	for _, r := range m.split(m.weights(m.level), round(m.rw), round(m.rh), cv.w, cv.h) {
		for y := r.y; y < r.y+r.h-1; y++ {
			for x := r.x; x < r.x+r.w-1; x++ {
				cv.set(x, y, floor)
			}
		}
		grp := m.groups[r.group]
		ts := grp.tiles
		if cells(len(ts), per) > m.slots(r) {
			// No room for the tiles of deleted files: show the living ones.
			ts = make([]*tile, 0, grp.live)
			for _, t := range grp.tiles {
				if t.dead == 0 {
					ts = append(ts, t)
				}
			}
		}
		for i := 0; i < len(ts); i += per {
			x, y, ok := m.slot(r, i/per)
			if !ok {
				break
			}
			cv.rect(x, y, sz.w, sz.h, m.pixelColor(ts[i:min(i+per, len(ts))], frame))
		}
		if r.label >= 0 {
			if l, ok := m.newLabel(r.group, r.label, r.x, r.w-1); ok {
				labels = append(labels, l)
			}
		}
	}
	return labels
}

// newLabel makes the label of a territory on a bar of w cells: its name and
// its number of files; only the name, or only the number, when there is not
// room for both.
func (m *Map) newLabel(gi, row, x, w int) (label, bool) {
	grp := m.groups[gi]
	name, count := skyline.Clean(grp.display), skyline.Group(grp.live)
	room := w - 1
	switch nw, cw := cell.StringWidth(name), cell.StringWidth(count); {
	case nw+1+cw <= room:
	case nw <= room:
		// The whole name says more than the count.
		count = ""
	case room-1-cw >= minNameCut:
		// A long name is cut short, with an ellipsis, rather than left out.
		name = skyline.Fit(name, room-1-cw)
	case cw <= room:
		name = ""
	default:
		return label{}, false
	}
	bar := labelBar
	if a := grp.leader(); a >= 0 {
		bar = cell.Lerp(labelBar, m.colors[a], tintShare*m.Vitality(gi))
	}
	return label{row: row, x: x, w: w, name: name, count: count, bar: bar}, true
}

// drawHeader draws the row on top: the name, the date, the commit and the
// files, and on the right, when there is no billboard, the authors seen so
// far, as many as fit.
func (m *Map) drawHeader(g *cell.Grid, authors bool) {
	g.Fill(0, 0, g.W, 1, headerBG)
	x := g.Text(1, 0, "repolapse", accent, nil)
	if m.name != "" {
		x = g.Text(x, 0, " · "+skyline.Clean(m.name), ink, nil)
	}
	date := "----------"
	if cur := m.Current(); cur != nil {
		date = cur.Date
	}
	x = g.Text(x+2, 0, date, white, nil)
	x = g.Text(x+2, 0, fmt.Sprintf("commit %s/%s · %s files", skyline.Group(m.applied), skyline.Group(len(m.commits)), skyline.Group(m.FileCount())), dimInk, nil)

	if !authors {
		return
	}
	right := g.W - 1
	var shown []int
	used := 0
	for _, a := range m.topAuthors(0) {
		n := 2 + cell.StringWidth(skyline.Clean(m.authors[a])) + 1
		if x+2+used+n > right {
			break
		}
		shown = append(shown, a)
		used += n
	}
	ax := right - used + 1
	for _, a := range shown {
		g.Put(ax, 0, '■', m.colors[a], nil)
		ax = g.Text(ax+2, 0, skyline.Clean(m.authors[a]), dimInk, nil) + 1
	}
}

// drawTicker writes the commit on show on the last row, as the city does:
// its short hash, its author in their colour, and its subject.
func (m *Map) drawTicker(g *cell.Grid) {
	y := g.H - 1
	g.Fill(0, y, g.W, 1, headerBG)
	cur := m.Current()
	if cur == nil {
		return
	}
	x := g.Text(1, y, cur.Short, accent, nil)
	x = g.Text(x+2, y, skyline.Clean(cur.Author), m.Color(cur.Author), nil)
	g.Text(x+2, y, skyline.Fit(skyline.Clean(cur.Subject), max(0, g.W-x-3)), ink, nil)
}

// drawSummary draws the panel with the totals, as the city does.
func (m *Map) drawSummary(g *cell.Grid) {
	if len(m.commits) == 0 {
		return
	}
	first, last := m.commits[0], m.commits[len(m.commits)-1]
	var top []string
	for _, a := range m.topAuthors(3) {
		top = append(top, fmt.Sprintf("%s (%s)", m.authors[a], skyline.Group(m.counts[a])))
	}
	lines := []string{
		fmt.Sprintf("%s: %s → %s", m.name, first.Date, last.Date),
		fmt.Sprintf("%s commits by %s authors", skyline.Group(len(m.commits)), skyline.Group(len(m.seen))),
		fmt.Sprintf("%s files in %d territories", skyline.Group(m.FileCount()), m.living()),
		"top authors: " + strings.Join(top, ", "),
	}
	w := 0
	for _, s := range lines {
		w = max(w, cell.StringWidth(s))
	}
	w = min(g.W-4, w+4)
	h := len(lines) + 2
	x0 := max(0, (g.W-w)/2)
	y0 := max(1, (g.H-h)/2)
	g.Fill(x0, y0, w, h, summaryBG)
	g.Text(x0, y0, "╔"+strings.Repeat("═", max(0, w-2))+"╗", accent, nil)
	g.Text(x0, y0+h-1, "╚"+strings.Repeat("═", max(0, w-2))+"╝", accent, nil)
	for i, s := range lines {
		g.Put(x0, y0+1+i, '║', accent, nil)
		g.Put(x0+w-1, y0+1+i, '║', accent, nil)
		col := dimInk
		if i == 0 {
			col = white
		}
		g.Text(x0+2, y0+1+i, skyline.Fit(skyline.Clean(s), w-4), col, nil)
	}
}
