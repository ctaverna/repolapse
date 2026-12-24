package skyline

import (
	"math"
	"math/rand/v2"
	"sort"

	"github.com/ctaverna/repolapse/internal/cell"
)

// partialBlocks are the blocks of one to seven eighths of a row, from the
// bottom. A tower's top row is one of them, so that its height is not a whole
// number of rows, and a change of scale is a smooth shrink instead of a jump.
var partialBlocks = []rune("▁▂▃▄▅▆▇")

// Colours of the buildings and what is on them.
var (
	glassNight = cell.RGB{R: 28, G: 32, B: 46}
	glassDay   = cell.RGB{R: 66, G: 80, B: 106}
	amberLight = cell.RGB{R: 196, G: 150, B: 70}
	scaffoldFG = cell.RGB{R: 236, G: 170, B: 40}
	scaffoldBG = cell.RGB{R: 48, G: 40, B: 30}
	craneYel   = cell.RGB{R: 245, G: 205, B: 40}
	hookGrey   = cell.RGB{R: 200, G: 200, B: 200}
	hookLoad   = cell.RGB{R: 200, G: 80, B: 40}
	ballast    = cell.RGB{R: 140, G: 140, B: 140}
	flashWhite = cell.RGB{R: 255, G: 255, B: 255}
	deleteFlag = cell.RGB{R: 255, G: 70, B: 50}
	deleteDark = cell.RGB{R: 14, G: 12, B: 16}
	dust       = cell.RGB{R: 150, G: 140, B: 125}
	curbDust   = cell.RGB{R: 110, G: 100, B: 90}
)

const (
	// nightWindows is the share of windows that are lit at night, in percent.
	nightWindows = 22
	// windowBlink: a lit window of the night goes dark for one of every four
	// periods of this many seconds. It is slow on purpose: it must not
	// flicker.
	windowBlinkSeconds = 5
	// tallShare: a tower this tall, as a share of the view, gets the tall
	// version of its roof.
	tallShare = 0.55
)

// drawBuildings draws every tower. A tower taller than the view is cut by the
// header.
func (c *City) drawBuildings(g *cell.Grid, frame int) {
	l := c.layout
	g.Top = max(l.Top-1, 0)
	defer func() { g.Top = 0 }()

	light := c.Daylight()
	_, hor := c.SkyColors()
	lk := 0.5 + 0.5*light
	night := 1 - light
	glass := cell.Lerp(glassNight, cell.Lerp(glassDay, hor, 0.4), light)
	amber := cell.Lerp(glass, amberLight, 0.8)
	period := uint32(max(1, windowBlinkSeconds*c.fps))

	for _, b := range c.Visible() {
		if !b.HasX {
			continue
		}
		left := int(math.Round(b.X))
		wd := b.Width
		base := l.Base
		tone := 0.84 + float64((b.Style>>5)%7)*0.05
		body := cell.Scale(districtColor(b.District), tone*lk)

		whole := int(math.Floor(b.Shown + 1e-9))
		eighths := int(math.Round((b.Shown - float64(whole)) * 8))
		if eighths == 8 {
			whole, eighths = whole+1, 0
		}
		rows := whole
		if eighths > 0 {
			rows++
		}

		if b.State == Demo {
			c.drawRubble(g, b, left, base, rows, frame, body)
			continue
		}

		buildP := 1.0
		if b.State == Build {
			buildP = float64(frame-b.Since) / float64(c.buildFrames)
		}

		top := base - whole + 1
		g.Fill(left, top, wd, whole, body)
		// A finished tower has a roof, which takes the top row of the body;
		// until then the top row is a partial block against the sky.
		roofOn := whole > 0 && buildP >= 1
		if eighths > 0 && !roofOn {
			for x := 0; x < wd; x++ {
				g.Put(left+x, base-whole, partialBlocks[eighths-1], body, nil)
			}
		}

		cols, glyph := windowColumns(b.Style, wd)
		nw := len(cols)
		visible := min(whole, max(0, base-g.Top+1))
		for fl := 0; fl < visible; fl++ {
			y := base - fl
			for ci, cx := range cols {
				col := glass
				if night > 0.3 {
					hsh := (b.Style ^ uint32(fl*7919+ci*104729)) * 2654435761
					if float64((hsh>>8)%100) < nightWindows*night && ((uint32(frame)+hsh%period)/period)%4 != 0 {
						col = amber
					}
				}
				g.Put(left+cx, y, glyph, col, nil)
			}
		}
		if whole > 0 && nw > 0 {
			c.drawLit(g, b, left, base, whole, cols, glyph, glass, frame)
		}

		if roofOn {
			c.drawRoof(g, b, left, base, whole, eighths, body, lk, frame)
		}
		if buildP < 1 {
			solid := int(float64(whole) * math.Min(1, buildP*1.2))
			c.drawScaffold(g, b, left, base, wd, rows, solid, frame)
		}
	}
}

// windowColumns says which columns of a tower have windows, and the glyph of
// a window, by the tower's style: a classic grid, a dense office, ribbon
// windows or glass with mullions.
func windowColumns(style uint32, wd int) ([]int, rune) {
	pat := (style >> 3) % 4
	if wd < 3 {
		cols := make([]int, wd)
		for i := range cols {
			cols[i] = i
		}
		return cols, '▪'
	}
	if pat == 0 && wd >= 5 {
		var cols []int
		for x := 1; x < wd-1; x += 2 {
			cols = append(cols, x)
		}
		return cols, '■'
	}
	cols := make([]int, 0, wd-2)
	for x := 1; x < wd-1; x++ {
		cols = append(cols, x)
	}
	return cols, []rune{'▪', '▪', '▀', '▌'}[pat]
}

type litItem struct {
	key uint32
	w   Window
}

// drawLit draws the windows lit by recent commits, in the colour of the
// author. A file's window is fixed by its path: the same relative height and
// the same column every time, so that it moves with the tower when the camera
// pulls back.
func (c *City) drawLit(g *cell.Grid, b *Building, left, base, whole int, cols []int, glyph rune, glass cell.RGB, frame int) {
	if len(b.Lit) == 0 {
		return
	}
	items := make([]litItem, 0, len(b.Lit))
	for k, w := range b.Lit {
		items = append(items, litItem{k, w})
	}
	// Two files can share a window: the later one wins, and of equals the
	// greater key, so that the picture does not depend on map order.
	sort.Slice(items, func(i, j int) bool {
		if items[i].w.Frame != items[j].w.Frame {
			return items[i].w.Frame < items[j].w.Frame
		}
		return items[i].key < items[j].key
	})
	fade := float64(c.fadeFrames)
	for _, it := range items {
		age := frame - it.w.Frame
		if age < 0 || age > c.fadeFrames {
			continue
		}
		k := float64(age) / fade
		fl := min(whole-1, int(float64(it.key*2654435761)/4294967296*float64(whole)))
		ci := int(((it.key ^ (it.key >> 15)) * 2246822519 >> 8) % uint32(len(cols)))
		x, y := left+cols[ci], base-fl
		col := it.w.Color
		switch it.w.Kind {
		case FileAdded:
			if k < 0.3 {
				peak := flashWhite
				if it.w.Grey {
					peak = cell.Lerp(col, flashWhite, GreyFlash)
				}
				g.Put(x, y, '█', cell.Lerp(peak, col, k/0.3), nil)
			} else {
				g.Put(x, y, '█', cell.Lerp(col, glass, (k-0.3)/0.7), nil)
			}
		case FileDeleted:
			if k < 0.35 {
				g.Put(x, y, 'x', deleteFlag, nil)
			} else {
				g.Put(x, y, glyph, cell.Lerp(deleteDark, glass, (k-0.35)/0.65), nil)
			}
		default:
			r := glyph
			if r == '▪' {
				r = '■'
			}
			g.Put(x, y, r, cell.Lerp(col, glass, k*k), nil)
		}
	}
}

// drawScaffold draws a site under construction: the scaffold over the floors
// not yet solid, and a crane or a hoist.
func (c *City) drawScaffold(g *cell.Grid, b *Building, left, base, wd, rows, solid, frame int) {
	for fl := solid; fl < max(rows, solid+1); fl++ {
		y := base - fl
		for x := 0; x < wd; x++ {
			v, hz := x%2 == 0, fl%2 == 0
			r := ' '
			switch {
			case v && hz:
				r = '┼'
			case v:
				r = '│'
			case hz:
				r = '─'
			}
			g.Put(left+x, y, r, scaffoldFG, &scaffoldBG)
		}
	}
	if b.Crane != CraneYes {
		// No crane for this site: a hoist on the side of the scaffold.
		top := base - max(rows, 1)
		g.Put(left+wd, top, '┐', scaffoldFG, nil)
		g.Put(left+wd, top+1+int(c.clock(frame)/2)%max(1, rows), '▪', hookLoad, nil)
		return
	}
	top := base - max(rows, 1) - 1
	mast := left + wd
	jib := top - 2
	for y := jib; y <= base; y++ {
		g.Put(mast, y, '║', craneYel, nil)
	}
	reach := max(5, wd+3)
	for x := 1; x <= reach; x++ {
		g.Put(mast-x, jib, '═', craneYel, nil)
	}
	for x := 1; x <= 3; x++ {
		g.Put(mast+x, jib, '═', craneYel, nil)
	}
	g.Put(mast, jib, '╬', craneYel, nil)
	g.Put(mast+3, jib+1, '█', ballast, nil)
	hook := mast - 1 - ((frame-b.Since)/2)%max(1, reach-1)
	for y := jib + 1; y <= top; y++ {
		g.Put(hook, y, '│', hookGrey, nil)
	}
	g.Put(hook, top+1, '▀', hookLoad, nil)
}

// drawRubble draws a building coming down: a heap that settles, and dust.
func (c *City) drawRubble(g *cell.Grid, b *Building, left, base, rows, frame int, body cell.RGB) {
	p := math.Min(1, float64(frame-b.Since)/float64(c.demoFrames))
	rng := rand.New(rand.NewPCG(uint64(left+100000)*31, uint64(frame)))
	fg, bg := cell.Scale(body, 1.1), cell.Scale(body, 0.6)
	for fl := 0; fl < rows; fl++ {
		for x := 0; x < b.Width; x++ {
			g.Put(left+x, base-fl, []rune("▓▒░")[rng.IntN(3)], fg, &bg)
		}
	}
	for i := 0; i < int(float64(b.Width*2)*(1-p))+1; i++ {
		x := left + rng.IntN(b.Width+2) - 1
		y := base - rows - rng.IntN(3)
		g.Put(x, y, []rune("░▒.")[rng.IntN(3)], dust, nil)
	}
	for x := 0; x < b.Width; x++ {
		g.Put(left+x, base, '▄', curbDust, nil)
	}
}
