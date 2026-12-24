package territory

import "math"

// The scale is a level. At the first levels a tile gets smaller step by step,
// each step taking about half the area of the one before or less: 4 by 4
// pixels with a gap, 3 by 3 with a gap, 3 by 3, 2 by 2, 2 by 1, 1 by 1. Past
// that a pixel stands for 2, 4, 8, ... files. The level only ever grows: the
// map pulls back, never forward.
const (
	// fillShare: when the map would take more than this share of the screen,
	// the level grows.
	fillShare = 0.9
	// slack is how much room the map is given over what its tiles need.
	slack = 1.2
	// ease is the share of the distance to its target the size of the map
	// covers in a frame.
	ease = 0.15
	// maxLevel bounds the level: a pixel then stands for 2^20 files.
	maxLevel = 23
)

// tileSize is the size of a tile at a level, in pixels: w by h, gap pixels
// apart, and per files to a tile (1 until a tile is one pixel).
type tileSize struct{ w, h, gap, per int }

// px and py are the distance from one tile to the next, across and down.
func (t tileSize) px() int { return t.w + t.gap }
func (t tileSize) py() int { return t.h + t.gap }

// sizes are the tiles of the first levels.
var sizes = [...]tileSize{{4, 4, 1, 1}, {3, 3, 1, 1}, {3, 3, 0, 1}, {2, 2, 0, 1}, {2, 1, 0, 1}, {1, 1, 0, 1}}

// sizeAt is the tile at a level.
// size is the tile at a level of this map: without the Gaps scenery, the
// tiles touch.
func (m *Map) size(level int) tileSize {
	t := sizeAt(level)
	if !m.scenery.Has(Gaps) {
		t.gap = 0
	}
	return t
}

func sizeAt(level int) tileSize {
	if level < len(sizes) {
		return sizes[level]
	}
	return tileSize{1, 1, 0, 1 << (level - len(sizes) + 1)}
}

// pixels is the size of the map area, in pixels: the whole screen, less the
// header row, the panels and the ticker.
func (m *Map) pixels() (pw, ph int) {
	return max(m.w, 0), 2 * max(m.h-m.top()-m.tickerRows(), 0)
}

// tickerRows is 1 with the ticker, 0 without it.
func (m *Map) tickerRows() int {
	if m.hud.Has(Ticker) && m.h > minMapRows+2 {
		return 1
	}
	return 0
}

// top is the screen row where the map area starts: under the header and the
// strip of the panels.
func (m *Map) top() int {
	t := m.panelLayout().rows
	if m.hud.Has(Header) {
		t++
	}
	return t
}

// SetSize tells the map the size of the screen in cells. The map is laid out
// for it at once, without easing.
func (m *Map) SetSize(w, h int) {
	m.w, m.h = max(w, 1), max(h, 1)
	m.fit(true)
}

// cells is the number of tile places a territory needs: one per tile, or one
// per pixel when a pixel stands for several files.
func cells(n, per int) int { return (n + per - 1) / per }

// weights is the area, in pixels, each territory needs at a level: its tiles,
// an edge and a label row. Only living files count: the tiles of deleted
// files are shown while there is room. A territory with no files needs none.
func (m *Map) weights(level int) []float64 {
	ts := m.size(level)
	w := make([]float64, len(m.groups))
	for i, g := range m.groups {
		if g.live == 0 {
			continue
		}
		q := math.Sqrt(float64(cells(g.live, ts.per) * ts.px() * ts.py()))
		w[i] = (q + 2) * (q + 4)
	}
	return w
}

// dims is the size of a map of area a at the shape of the map area, capped to
// it.
func dims(a float64, pw, ph int) (float64, float64) {
	if a <= 0 || pw <= 0 || ph <= 0 {
		return 0, 0
	}
	w := math.Sqrt(a * float64(pw) / float64(ph))
	h := a / w
	return math.Min(w, float64(pw)), math.Min(h, float64(ph))
}

// fit raises the level while the map does not fit, and moves the size of the
// map toward what it needs: straight there when now is set.
func (m *Map) fit(now bool) {
	pw, ph := m.pixels()
	if m.col != nil {
		m.col.view(pw, ph, now)
		return
	}
	tw, th := 0.0, 0.0
	if pw >= 2 && ph >= 2 {
		tw, th = m.target(pw, ph)
	}
	if now || !m.sized {
		m.rw, m.rh, m.sized = tw, th, true
		return
	}
	m.rw += (tw - m.rw) * ease
	m.rh += (th - m.rh) * ease
}

// target finds the level and the size the map needs on a map area of pw by ph
// pixels, raising the level when it must.
func (m *Map) target(pw, ph int) (float64, float64) {
	area := float64(pw * ph)
	for {
		w := m.weights(m.level)
		total := 0.0
		for _, v := range w {
			total += v
		}
		if total == 0 {
			return 0, 0
		}
		if total > fillShare*area && m.level < maxLevel {
			m.level++
			continue
		}
		for a := math.Min(total*slack, area); ; a = math.Min(a*1.1, area) {
			tw, th := dims(a, pw, ph)
			if m.allFit(w, round(tw), round(th), pw, ph) {
				return tw, th
			}
			if a >= area {
				break
			}
		}
		if m.level >= maxLevel {
			return float64(pw), float64(ph)
		}
		m.level++
	}
}

func round(v float64) int { return int(math.Round(v)) }

// allFit tells whether every territory's tiles fit in its rectangle when the
// map is rw by rh pixels.
func (m *Map) allFit(w []float64, rw, rh, pw, ph int) bool {
	for _, r := range m.split(w, rw, rh, pw, ph) {
		g := m.groups[r.group]
		if m.slots(r) < cells(g.live, m.per()) {
			return false
		}
	}
	return true
}

// per is the number of files a pixel stands for at the current level.
func (m *Map) per() int {
	return m.size(m.level).per
}
