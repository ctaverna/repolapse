package skyline

import (
	"math"
	"sort"
	"strconv"

	"github.com/ctaverna/repolapse/internal/cell"
)

// The zoom cue is what makes a pull-back of the camera felt without a word
// being written about it. Towers shrink together; the cue is something fixed
// to the world that they shrink against, so that the eye reads the change as
// camera movement. It comes in with the pull-back and goes out some frames
// after the camera has arrived. It is drawn behind the towers, so it never
// hides one.
//
// It has two parts, which share the same lines:
//
//   - a grid: faint dashed horizontal lines across the sky at round numbers
//     of files, which sink toward the street as the scale grows;
//   - a ruler: short ticks beside the first tower at the same heights, with
//     the number of files when there is room for it.
//
// The only text is those numbers.
const (
	// zoomCueRamp is the number of frames the cue takes to come in.
	zoomCueRamp = 3
	// gridMinSpacing and gridFullSpacing: a level of lines closer together
	// than the first, in rows, is not drawn; it is drawn fully at the second.
	// In between it fades, so that levels cross-fade as the scale grows.
	gridMinSpacing  = 3.0
	gridFullSpacing = 5.0
	// gridInk is how strongly a line shows, from 0 (not at all) to 1.
	gridInk = 0.42
	// labelFrom: a tick at least this visible gets its number.
	labelFrom = 0.6
	// tickInk is how strongly a tick shows.
	tickInk = 0.8
)

var gridColor = cell.RGB{R: 205, G: 222, B: 255}

// cueStrength says how much of the cue to show at a frame: 0 when the camera
// has been still for a while, up to 1 during a pull-back.
func (c *City) cueStrength(frame int) float64 {
	if c.zoomFrom == 0 {
		return 0
	}
	in := math.Min(1, float64(frame-c.zoomStart+1)/zoomCueRamp)
	if c.scale < c.target {
		return math.Max(0, in)
	}
	out := 1 - float64(frame-c.zoomEnd)/float64(zoomMemory)
	return math.Max(0, math.Min(1, in)*math.Min(1, out))
}

// rowOf says where, on the screen, something at a height of h rows above the
// street stands: the row, and how far down in that row (0 at the top, 1 at the
// bottom). A tower with Shown floors has its top at this height.
func (c *City) rowOf(h float64) (row int, frac float64) {
	y := float64(c.layout.Base+1) - h
	row = int(math.Floor(y))
	return row, y - float64(row)
}

// lineRune is a thin horizontal line at the top, the middle or the bottom of
// a cell, whichever is nearer to frac.
func lineRune(frac float64) rune {
	switch {
	case frac < 1.0/3:
		return '▔'
	case frac < 2.0/3:
		return '─'
	}
	return '▁'
}

// drawZoomCue draws the cue behind the towers.
func (c *City) drawZoomCue(g *cell.Grid, frame int) {
	k := c.cueStrength(frame)
	if k <= 0 {
		return
	}
	g.Top = max(c.layout.Top-1, 0)
	defer func() { g.Top = 0 }()
	c.drawGrid(g, k)
	c.drawTicks(g, k)
}

// gridLine is a line of the grid: at k files, at a row, with a strength.
type gridLine struct {
	Files int
	Row   int
	Frac  float64
	Alpha float64
}

// ladder is the round numbers of files that lines are drawn at: 1, 2, 5, 10,
// 20, 50, 100, ...
var ladder = func() []int {
	var out []int
	for p := 1; p <= 100000000; p *= 10 {
		out = append(out, p, 2*p, 5*p)
	}
	return out
}()

func smooth(t float64) float64 {
	t = math.Max(0, math.Min(1, t))
	return t * t * (3 - 2*t)
}

// gridLines gives the lines of the grid at the current scale. A level (every
// 10 files, every 20, ...) shows when its lines are far enough apart on the
// screen; as the scale grows the finer level fades out and the coarser one
// takes over, so there is always a grid and never a crowd.
func (c *City) gridLines() []gridLine {
	l := c.layout
	maxH := float64(l.Base - (l.Top - 1) + 1)
	alpha := make([]float64, len(ladder))
	finest := -1
	for i, s := range ladder {
		spacing := float64(s*100) / float64(c.scale)
		alpha[i] = smooth((spacing - gridMinSpacing) / (gridFullSpacing - gridMinSpacing))
		if alpha[i] > 0 && finest < 0 {
			finest = i
		}
	}
	if finest < 0 {
		return nil
	}
	step := ladder[finest]
	var out []gridLine
	for k := step; ; k += step {
		h := float64(k*100) / float64(c.scale)
		if h > maxH {
			break
		}
		a := 0.0
		for i, s := range ladder {
			if k%s == 0 && alpha[i] > a {
				a = alpha[i]
			}
		}
		if a <= 0 {
			continue
		}
		row, frac := c.rowOf(h)
		out = append(out, gridLine{k, row, frac, a})
	}
	return out
}

func (c *City) drawGrid(g *cell.Grid, strength float64) {
	for _, ln := range c.gridLines() {
		if ln.Row < g.Top || ln.Row > c.layout.Base {
			continue
		}
		r := lineRune(ln.Frac)
		for x := 0; x < g.W; x++ {
			if x%4 >= 2 {
				continue
			}
			bg := g.At(x, ln.Row).BG
			g.Put(x, ln.Row, r, cell.Lerp(bg, gridColor, gridInk*ln.Alpha*strength), nil)
		}
	}
}

// extent is the columns the standing towers cover.
func (c *City) extent() (x0, x1 int, ok bool) {
	first := true
	for _, b := range c.Visible() {
		if !b.HasX {
			continue
		}
		l, r := int(math.Round(b.X)), int(math.Round(b.X))+b.Width
		if first {
			x0, x1, first = l, r, false
		} else {
			x0, x1 = min(x0, l), max(x1, r)
		}
	}
	return x0, x1, !first
}

func (c *City) drawTicks(g *cell.Grid, strength float64) {
	x0, _, ok := c.extent()
	if !ok {
		return
	}
	lines := c.gridLines()
	sort.Slice(lines, func(i, j int) bool { return lines[i].Files < lines[j].Files })
	tx := max(0, x0-3)
	for _, ln := range lines {
		if ln.Row < g.Top || ln.Row > c.layout.Base {
			continue
		}
		r := lineRune(ln.Frac)
		for dx := 0; dx < 2; dx++ {
			bg := g.At(tx+dx, ln.Row).BG
			g.Put(tx+dx, ln.Row, r, cell.Lerp(bg, gridColor, tickInk*ln.Alpha*strength), nil)
		}
		if ln.Alpha >= labelFrom {
			label := strconv.Itoa(ln.Files)
			lx := tx - len(label) - 1
			if lx >= 0 {
				bg := g.At(lx, ln.Row).BG
				g.Text(lx, ln.Row, label, cell.Lerp(bg, gridColor, tickInk*ln.Alpha*strength), nil)
			}
		}
	}
}
