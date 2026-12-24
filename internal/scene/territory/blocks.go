package territory

// rect is the rectangle of a territory in the blocks shape, in pixels of the
// map area. Its last column and row are left empty: the edge between two
// territories.
type rect struct {
	group      int
	x, y, w, h int
	// label is the cell row of the label (rows of the map area), -1 when
	// the rectangle has no room for one; fy is the first pixel row of tiles.
	label, fy int
}

// split lays out the territories that have tiles, in plan order, on a map of
// rw by rh pixels centred on a map area of pw by ph: an ordered binary split,
// which keeps each territory on the same side of the map as the map grows.
func (m *Map) split(w []float64, rw, rh, pw, ph int) []rect {
	rw, rh = min(max(rw, 0), pw), min(max(rh, 0), ph)
	if rw < 2 || rh < 2 {
		return nil
	}
	var items []int
	for i, v := range w {
		if v > 0 {
			items = append(items, i)
		}
	}
	if len(items) == 0 {
		return nil
	}
	x0 := (pw - rw) / 2
	y0 := (ph - rh) / 4 * 2 // even, so that label rows are whole cells
	out := make([]rect, 0, len(items))
	var cut func(items []int, x, y, cw, ch int)
	cut = func(items []int, x, y, cw, ch int) {
		if len(items) == 1 {
			out = append(out, m.newRect(items[0], x, y, cw, ch))
			return
		}
		total := 0.0
		for _, i := range items {
			total += w[i]
		}
		k, acc, best := 1, 0.0, total
		for j := 0; j < len(items)-1; j++ {
			acc += w[items[j]]
			if d := abs(acc - total/2); d < best {
				best, k = d, j+1
			}
		}
		left := 0.0
		for _, i := range items[:k] {
			left += w[i]
		}
		f := left / total
		// A side is never cut thinner than one tile with its edge (and, across
		// rows, its label), so that a small territory next to a large one is
		// not a sliver with no room for a tile.
		ts := m.size(m.level)
		if cw >= ch {
			lw := clampCut(round(float64(cw)*f), ts.px()+1, cw)
			cut(items[:k], x, y, lw, ch)
			cut(items[k:], x+lw, y, cw-lw, ch)
		} else {
			lh := clampCut(round(float64(ch)*f), ts.py()+4, ch)
			cut(items[:k], x, y, cw, lh)
			cut(items[k:], x, y+lh, cw, ch-lh)
		}
	}
	cut(items, x0, y0, rw, rh)
	return out
}

// clampCut keeps a cut at v at least least from both ends of a side of n,
// or in the middle when the side is too short for that.
func clampCut(v, least, n int) int {
	if 2*least > n {
		return n / 2
	}
	return min(max(v, least), n-least)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// newRect places the label row of a rectangle when there is room for it.
func (m *Map) newRect(g, x, y, w, h int) rect {
	r := rect{group: g, x: x, y: y, w: w, h: h, label: -1, fy: y}
	if cr := (y + 1) / 2; 2*cr+1 <= y+h-2 && w-1 >= 3 {
		r.label, r.fy = cr, 2*cr+2
	}
	return r
}

// grid is the number of tile columns and rows a rectangle holds at the
// current level.
func (m *Map) grid(r rect) (cols, rows int) {
	ts := m.size(m.level)
	return max(0, (r.w-1)/ts.px()), max(0, (r.y+r.h-1-r.fy)/ts.py())
}

// slots is the number of tile places of a rectangle.
func (m *Map) slots(r rect) int {
	c, rows := m.grid(r)
	return c * rows
}

// slot is the top left pixel of the tile place i of a rectangle, with ok
// false when the place is outside it.
func (m *Map) slot(r rect, i int) (x, y int, ok bool) {
	cols, rows := m.grid(r)
	if cols == 0 || i/cols >= rows {
		return 0, 0, false
	}
	ts := m.size(m.level)
	return r.x + ts.gap + (i%cols)*ts.px(), r.fy + ts.gap + (i/cols)*ts.py(), true
}
