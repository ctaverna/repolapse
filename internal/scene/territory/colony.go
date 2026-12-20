package territory

import (
	"hash/crc32"
	"math"
	"sort"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// The colony shape. Files live on a plane of sites, one file to a site. Each
// territory has a seed, fixed before the replay, and grows from it: a new
// file takes the free site next to its colony that scores lowest, by distance
// from the seed bent by a smooth noise, so that the patch grows in lobes, like
// a colony of bacteria. Two colonies never touch.
//
// The view is the box around the living sites, scaled into the screen at any
// number of pixels per site, so that the pull-back is smooth. The scale only
// ever shrinks while the replay runs.
const (
	// colonyRoom is the number of sites of the plane for each file of the
	// most files the history has at once. The seeds are spread by the mean
	// size of each territory, so that the plane is filled by what is there
	// most of the time, not by a peak that lasts a few commits.
	colonyRoom = 3.0
	// colonyAspect is the width of the plane over its height, in sites.
	colonyAspect = 1.5
	// maxSiteScale is the most pixels a site may take a side.
	maxSiteScale = 4.0
	// viewMargin is the number of sites shown around the living ones, and
	// viewFill the share of the screen the box may take.
	viewMargin = 2
	viewFill   = 0.94
	// lobeSites is the size, in sites, of the bumps of the smooth noise that
	// bends the growth, lobeBend how much it bends it, and grain how much a
	// fine noise roughens the edge.
	lobeSites = 5.0
	lobeBend  = 0.9
	grain     = 0.6
	// rimShare is how far toward white the edge of a colony goes at full
	// vitality, and breathSeconds how long its slow pulse lasts.
	rimShare      = 0.6
	breathSeconds = 2.0
	// growGap is the empty sites a growing colony keeps from the others.
	growGap = 2

	// The ripple: how far, in sites, a pixel may look away from its site in
	// a still colony and in addition at full vitality; the size of its waves
	// in sites, and how long one takes to change, in seconds.
	wobble        = 0.12
	wobbleVital   = 0.45
	wobbleSites   = 3.0
	wobbleSeconds = 1.2
	// wobblePixels and wobblePixelsVital are the same reach in pixels of the
	// screen, which counts when the sites are smaller than a pixel.
	wobblePixels      = 0.5
	wobblePixelsVital = 1.0
	// The halo of a colony with vitality: specks on the empty pixels around
	// it. haloMin is the least vitality that has a halo and a rim, haloShare
	// the share of the empty pixels around it lit at full vitality,
	// haloAlpha how strong a speck is, haloPixels and haloSeconds the size
	// and pace of its noise.
	haloMin     = 0.05
	haloShare   = 0.7
	haloAlpha   = 0.6
	haloPixels  = 1.5
	haloSeconds = 0.5
)

// colony is the plane of the colony shape and its view.
type colony struct {
	w, h  int
	owner []int32 // group of the file at each site, -1 when free
	at    []*tile // the tile at each site
	seeds []int   // site of the seed of each group, -1 for a group with no files ever
	edge  []map[int]struct{}

	rows, cols []int // living sites in each row and column of the plane
	sumX, sumY []float64
	count      []int

	scale, cx, cy float64 // pixels per site, and the site at the middle of the screen
	viewSet       bool

	// offX and offY are how far, in sites, each colony is drawn from where
	// it is: after a move it is drawn where it was, and the offset goes back
	// to 0 by the next move, so that a colony glides instead of jumping.
	offX, offY []float64
}

// historySizes reads a history once and returns the mean number of files of each
// group over the commits, and the largest number of files there are at once.
func historySizes(p *plan.Plan, h *history.History) (mean []float64, most int) {
	live := make([]int, p.Len())
	mean = make([]float64, p.Len())
	total := 0
	known := make(map[string]bool, len(h.Initial))
	bump := func(g, d int) {
		live[g] += d
		total += d
		most = max(most, total)
	}
	for _, f := range h.Initial {
		known[f] = true
		bump(p.Lookup(f), 1)
	}
	for i := range h.Commits {
		for _, ch := range h.Commits[i].Changes {
			switch {
			case ch.Status == 'D' && known[ch.Path]:
				delete(known, ch.Path)
				bump(p.Lookup(ch.Path), -1)
			case ch.Status != 'D' && !known[ch.Path]:
				known[ch.Path] = true
				bump(p.Lookup(ch.Path), 1)
			}
		}
		for g, n := range live {
			mean[g] += float64(n)
		}
	}
	for g := range mean {
		// Every group gets a seed, even one whose files come and go at once.
		mean[g] = max(mean[g]/float64(max(1, len(h.Commits))), 0.5)
	}
	return mean, most
}

func newColony(p *plan.Plan, h *history.History, groups int) *colony {
	mean, most := historySizes(p, h)
	total := max(float64(most)*colonyRoom, 48)
	w := int(math.Ceil(math.Sqrt(total * colonyAspect)))
	hh := int(math.Ceil(total / float64(w)))
	c := &colony{
		w: w, h: hh, owner: make([]int32, w*hh), at: make([]*tile, w*hh),
		seeds: make([]int, groups), edge: make([]map[int]struct{}, groups),
		rows: make([]int, hh), cols: make([]int, w),
		sumX: make([]float64, groups), sumY: make([]float64, groups), count: make([]int, groups),
		offX: make([]float64, groups), offY: make([]float64, groups),
	}
	for i := range c.owner {
		c.owner[i] = -1
	}
	for g := range c.seeds {
		c.seeds[g] = -1
		c.edge[g] = make(map[int]struct{})
	}
	for _, r := range orderedSplit(mean, 0, 0, w, hh) {
		// A seed in a corner of the plane is brought inside the dish.
		x, y := float64(r.x+r.w/2), float64(r.y+r.h/2)
		for k := 0; k < 20 && !c.inDish(int(x), int(y)); k++ {
			x = float64(w)/2 + (x-float64(w)/2)*0.9
			y = float64(hh)/2 + (y-float64(hh)/2)*0.9
		}
		c.seeds[r.group] = int(y)*w + int(x)
	}
	return c
}

// dish is how far a point is from the middle of the plane, as a share of
// the ellipse inside it: 1 on the edge of the dish.
func (c *colony) dish(x, y float64) float64 {
	dx := (x - float64(c.w)/2) / (float64(c.w) / 2)
	dy := (y - float64(c.h)/2) / (float64(c.h) / 2)
	return math.Hypot(dx, dy)
}

// inDish tells whether a site is inside the dish: the ellipse that fits the
// plane. Nothing grows or moves outside it, so the colonies, however many,
// fill a round dish and not the corners of a rectangle.
func (c *colony) inDish(x, y int) bool { return c.dish(float64(x)+0.5, float64(y)+0.5) <= 1 }

// orderedSplit cuts a rectangle into one rectangle per item of positive
// weight, in order, with areas in proportion to the weights.
func orderedSplit(w []float64, x, y, cw, ch int) []rect {
	var items []int
	for i, v := range w {
		if v > 0 {
			items = append(items, i)
		}
	}
	var out []rect
	var cut func(items []int, x, y, cw, ch int)
	cut = func(items []int, x, y, cw, ch int) {
		if len(items) == 0 {
			return
		}
		if len(items) == 1 {
			out = append(out, rect{group: items[0], x: x, y: y, w: cw, h: ch})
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
		if cw >= ch {
			lw := round(float64(cw) * f)
			cut(items[:k], x, y, lw, ch)
			cut(items[k:], x+lw, y, cw-lw, ch)
		} else {
			lh := round(float64(ch) * f)
			cut(items[:k], x, y, cw, lh)
			cut(items[k:], x, y+lh, cw, ch-lh)
		}
	}
	cut(items, x, y, cw, ch)
	return out
}

// hash01 is a number in [0, 1) fixed by a site and a group.
func hash01(x, y, g int) float64 {
	var b [12]byte
	for i, v := range [3]int{x, y, g} {
		u := uint32(int32(v))
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = byte(u), byte(u>>8), byte(u>>16), byte(u>>24)
	}
	return float64(crc32.ChecksumIEEE(b[:])%100003) / 100003
}

// smooth is a value noise in [0, 1): random at the corners of cells of
// lobeSites, and in between a smooth blend of them.
func smooth(x, y, g int) float64 {
	fx, fy := float64(x)/lobeSites, float64(y)/lobeSites
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(ix), fy-float64(iy)
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	a := hash01(ix, iy, g+7919)
	b := hash01(ix+1, iy, g+7919)
	c := hash01(ix, iy+1, g+7919)
	d := hash01(ix+1, iy+1, g+7919)
	return a + (b-a)*tx + (c-a)*ty + (a-b-c+d)*tx*ty
}

// score is how much a group wants a site: lower is better.
func (c *colony) score(s, g int) float64 {
	sx, sy := c.seeds[g]%c.w, c.seeds[g]/c.w
	x, y := s%c.w, s/c.w
	d := math.Hypot(float64(x-sx), float64(y-sy))
	return d*(1-lobeBend/2+lobeBend*smooth(x, y, g)) + grain*hash01(x, y, g)
}

// valid tells whether a site is free for a group: free, and with no file of
// another group within growGap sites.
func (c *colony) valid(s, g int) bool {
	if s < 0 || s >= len(c.owner) || c.owner[s] >= 0 {
		return false
	}
	x, y := s%c.w, s/c.w
	if !c.inDish(x, y) {
		return false
	}
	for dy := -growGap; dy <= growGap; dy++ {
		for dx := -growGap; dx <= growGap; dx++ {
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= c.w || ny >= c.h {
				continue
			}
			if o := c.owner[ny*c.w+nx]; o >= 0 && int(o) != g {
				return false
			}
		}
	}
	return true
}

// neighbours4 calls f with the sites left, right, above and below a site.
func (c *colony) neighbours4(s int, f func(n int)) {
	x, y := s%c.w, s/c.w
	if x > 0 {
		f(s - 1)
	}
	if x < c.w-1 {
		f(s + 1)
	}
	if y > 0 {
		f(s - c.w)
	}
	if y < c.h-1 {
		f(s + c.w)
	}
}

// place finds a site for a new file of a group and takes it. It returns -1
// when the plane has no room left for the group.
func (c *colony) place(g int) int {
	if c.seeds[g] < 0 {
		return -1
	}
	best, bestScore := -1, math.Inf(1)
	for s := range c.edge[g] {
		if !c.valid(s, g) {
			delete(c.edge[g], s)
			continue
		}
		if sc := c.score(s, g); sc < bestScore || (sc == bestScore && s < best) {
			best, bestScore = s, sc
		}
	}
	if best < 0 {
		best = c.nearest(g)
	}
	if best >= 0 {
		c.take(best, g)
	}
	return best
}

// nearest is the best free site for a group on the smallest ring around its
// seed that has one: where its first file goes, or where a colony that has
// been hemmed in starts again.
func (c *colony) nearest(g int) int {
	sx, sy := c.seeds[g]%c.w, c.seeds[g]/c.w
	for r := 0; r < max(c.w, c.h); r++ {
		best, bestScore := -1, math.Inf(1)
		for y := sy - r; y <= sy+r; y++ {
			for x := sx - r; x <= sx+r; x++ {
				if (y != sy-r && y != sy+r && x != sx-r && x != sx+r) || x < 0 || y < 0 || x >= c.w || y >= c.h {
					continue
				}
				s := y*c.w + x
				if !c.valid(s, g) {
					continue
				}
				if sc := c.score(s, g); sc < bestScore || (sc == bestScore && s < best) {
					best, bestScore = s, sc
				}
			}
		}
		if best >= 0 {
			return best
		}
	}
	return -1
}

func (c *colony) take(s, g int) {
	c.owner[s] = int32(g)
	delete(c.edge[g], s)
	x, y := s%c.w, s/c.w
	c.rows[y]++
	c.cols[x]++
	c.sumX[g] += float64(x)
	c.sumY[g] += float64(y)
	c.count[g]++
	c.neighbours4(s, func(n int) {
		if c.owner[n] < 0 {
			c.edge[g][n] = struct{}{}
		}
	})
}

// free gives a site back. The free sites around it may now be free for the
// colonies next to them again.
func (c *colony) free(g, s int) {
	if s < 0 || c.owner[s] < 0 {
		return
	}
	c.owner[s], c.at[s] = -1, nil
	x, y := s%c.w, s/c.w
	c.rows[y]--
	c.cols[x]--
	c.sumX[g] -= float64(x)
	c.sumY[g] -= float64(y)
	c.count[g]--
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= c.w || ny >= c.h || c.owner[ny*c.w+nx] >= 0 {
				continue
			}
			n := ny*c.w + nx
			c.neighbours4(n, func(m int) {
				if o := c.owner[m]; o >= 0 {
					c.edge[o][n] = struct{}{}
				}
			})
		}
	}
}

// bounds is the box of the living sites, with ok false when there are none.
func (c *colony) bounds() (x0, y0, x1, y1 int, ok bool) {
	x0, x1 = first(c.cols), last(c.cols)
	y0, y1 = first(c.rows), last(c.rows)
	return x0, y0, x1, y1, x0 >= 0
}

func first(v []int) int {
	for i, n := range v {
		if n > 0 {
			return i
		}
	}
	return -1
}

func last(v []int) int {
	for i := len(v) - 1; i >= 0; i-- {
		if v[i] > 0 {
			return i
		}
	}
	return -1
}

// view moves the view toward the box of the living sites: straight there when
// now is set. While the replay runs the scale only shrinks.
func (c *colony) view(pw, ph int, now bool) {
	x0, y0, x1, y1, ok := c.bounds()
	if !ok || pw < 2 || ph < 2 {
		return
	}
	bw, bh := float64(x1-x0+1+2*viewMargin), float64(y1-y0+1+2*viewMargin)
	ts := math.Min(maxSiteScale, viewFill*math.Min(float64(pw)/bw, float64(ph)/bh))
	tcx, tcy := float64(x0+x1+1)/2, float64(y0+y1+1)/2
	if now || !c.viewSet {
		c.scale, c.cx, c.cy, c.viewSet = ts, tcx, tcy, true
		return
	}
	if ts < c.scale {
		c.scale += (ts - c.scale) * ease
	}
	c.cx += (tcx - c.cx) * ease
	c.cy += (tcy - c.cy) * ease
}

// drawColony draws the colony shape and returns its labels.
func (m *Map) drawColony(cv *canvas, frame int) []label {
	c := m.col
	if !c.viewSet || c.scale <= 0 {
		return nil
	}
	vit := make([]float64, len(m.groups))
	for i := range m.groups {
		vit[i] = m.Vitality(i)
	}
	sec := float64(frame) / float64(m.fps)
	breath := 0.75 + 0.25*math.Sin(2*math.Pi*sec/breathSeconds)
	inv := 1 / c.scale
	moving := c.movingGroups()
	gid := make([]int32, cv.w*cv.h) // the colony drawn at each pixel, -1 for none
	for i := range gid {
		gid[i] = -1
	}
	for py := 0; py < cv.h; py++ {
		fy0 := c.cy + (float64(py)+0.5-float64(cv.h)/2)*inv
		for px := 0; px < cv.w; px++ {
			fx0 := c.cx + (float64(px)+0.5-float64(cv.w)/2)*inv
			// The plane ripples: each pixel looks at a site moved by a noise
			// that drifts with time, more in a colony with vitality, so that
			// edges wobble like a living membrane.
			fx, fy := fx0, fy0
			if m.scenery.Has(Life) {
				// At least a pixel or so on screen, however small the sites.
				v := c.near(int(math.Floor(fx0)), int(math.Floor(fy0)), vit)
				amp := math.Max(wobble+wobbleVital*v, (wobblePixels+wobblePixelsVital*v)*inv)
				ws := math.Max(wobbleSites, 3*inv)
				fx += amp * (2*noise3(fx0/ws, fy0/ws, sec/wobbleSeconds, 1) - 1)
				fy += amp * (2*noise3(fx0/ws, fy0/ws, sec/wobbleSeconds, 2) - 1)
			}
			var t *tile
			if c.scale >= 1 {
				s := c.siteUnder(fx, fy, moving)
				if s >= 0 {
					t = c.at[s]
				}
				// The ripple never carries one colony over another.
				if s0 := c.siteUnder(fx0, fy0, moving); t != nil && s0 >= 0 && c.owner[s0] >= 0 && int(c.owner[s0]) != t.group {
					t = nil
				}
			} else {
				t, _ = c.latest(fx-inv/2, fy-inv/2, fx+inv/2, fy+inv/2)
			}
			if t == nil {
				continue
			}
			cv.set(px, py, m.tileColor(t, frame))
			gid[py*cv.w+px] = int32(t.group)
		}
	}
	// Where two colonies meet on screen (when a pixel stands for more than a
	// site, or the ripple brings them close) a dark line is left between
	// them, so that each colony keeps its outline.
	for py := 0; py < cv.h; py++ {
		for px := 0; px < cv.w; px++ {
			g := gid[py*cv.w+px]
			if g < 0 {
				continue
			}
			if (px+1 < cv.w && gid[py*cv.w+px+1] >= 0 && gid[py*cv.w+px+1] != g) ||
				(py+1 < cv.h && gid[(py+1)*cv.w+px] >= 0 && gid[(py+1)*cv.w+px] != g) {
				cv.set(px, py, background)
				gid[py*cv.w+px] = -2 // a line: neither a colony nor room for a speck
			}
		}
	}
	if m.scenery.Has(Life) {
		m.drawLife(cv, gid, vit, sec, breath)
	}
	return m.colonyLabels(cv)
}

// drawLife draws, on the pixels of the screen and so at any scale, what
// makes a busy colony look alive: its rim, the pixels on its edge, shines
// and breathes; and specks of its colour come and go on the empty pixels
// around it.
func (m *Map) drawLife(cv *canvas, gid []int32, vit []float64, sec, breath float64) {
	at := func(x, y int) int32 {
		if x < 0 || y < 0 || x >= cv.w || y >= cv.h {
			return -1
		}
		return gid[y*cv.w+x]
	}
	src := append([]cell.RGB(nil), cv.pix...)
	for py := 0; py < cv.h; py++ {
		for px := 0; px < cv.w; px++ {
			g := gid[py*cv.w+px]
			if g >= 0 {
				v := vit[g]
				if v < haloMin {
					continue
				}
				edge := false
				for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					if at(px+d[0], py+d[1]) != g {
						edge = true
						break
					}
				}
				if edge {
					cv.set(px, py, cell.Lerp(src[py*cv.w+px], white, rimShare*v*breath))
				}
				continue
			}
			// An empty pixel next to a busy colony: a speck, now and then.
			best, bv := -1, 0.0
			var bc cell.RGB
			for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}} {
				if h := at(px+d[0], py+d[1]); h >= 0 && vit[h] > bv {
					best, bv, bc = int(h), vit[h], src[(py+d[1])*cv.w+px+d[0]]
				}
			}
			if best < 0 || bv < haloMin {
				continue
			}
			if noise3(float64(px)/haloPixels, float64(py)/haloPixels, sec/haloSeconds, 3) < 1-haloShare*bv {
				continue
			}
			cv.set(px, py, cell.Lerp(background, bc, haloAlpha*(0.5+0.5*bv)))
		}
	}
}

// movingGroups lists the colonies drawn away from where they are.
func (c *colony) movingGroups() []int {
	var out []int
	for g := range c.offX {
		if c.offX[g] != 0 || c.offY[g] != 0 {
			out = append(out, g)
		}
	}
	return out
}

// siteUnder is the site drawn at a point of the plane: a site of a moving
// colony, where that colony is drawn, or else the site there, unless its
// colony is drawn somewhere else for now. -1 when none.
func (c *colony) siteUnder(fx, fy float64, moving []int) int {
	for _, g := range moving {
		s := c.siteAt(int(math.Floor(fx-c.offX[g])), int(math.Floor(fy-c.offY[g])))
		if s >= 0 && int(c.owner[s]) == g {
			return s
		}
	}
	s := c.siteAt(int(math.Floor(fx)), int(math.Floor(fy)))
	if s >= 0 && c.owner[s] >= 0 {
		if g := c.owner[s]; c.offX[g] != 0 || c.offY[g] != 0 {
			return -1
		}
	}
	return s
}

// near is the vitality of the colony at a site, or of a colony next to it,
// 0 when there is none.
func (c *colony) near(x, y int, vit []float64) float64 {
	best := 0.0
	for _, d := range [5][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		if s := c.siteAt(x+d[0], y+d[1]); s >= 0 && c.owner[s] >= 0 {
			best = max(best, vit[c.owner[s]])
		}
	}
	return best
}

// noise3 is a value noise in [0, 1) over a plane and time: smooth in all
// three, the same for the same arguments.
func noise3(x, y, t float64, k int) float64 {
	it := math.Floor(t)
	f := t - it
	f = f * f * (3 - 2*f)
	a := noise2(x, y, int(it)*7+k*104729)
	b := noise2(x, y, (int(it)+1)*7+k*104729)
	return a + (b-a)*f
}

// noise2 is a smooth value noise in [0, 1) over a plane, on cells of 1.
func noise2(x, y float64, k int) float64 {
	ix, iy := math.Floor(x), math.Floor(y)
	tx, ty := x-ix, y-iy
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	i, j := int(ix), int(iy)
	a := hash01(i, j, k)
	b := hash01(i+1, j, k)
	cc := hash01(i, j+1, k)
	d := hash01(i+1, j+1, k)
	return a + (b-a)*tx + (cc-a)*ty + (a-b-cc+d)*tx*ty
}

func (c *colony) siteAt(x, y int) int {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return -1
	}
	return y*c.w + x
}

// latest is the tile touched last among the sites of a box, alive first. A
// box that holds sites of two colonies is left empty, so that the space
// between colonies still shows when a pixel stands for several sites.
func (c *colony) latest(x0, y0, x1, y1 float64) (*tile, int) {
	var best *tile
	bs := -1
	for y := int(math.Floor(y0)); y < int(math.Ceil(y1)); y++ {
		for x := int(math.Floor(x0)); x < int(math.Ceil(x1)); x++ {
			s := c.siteAt(x, y)
			if s < 0 || c.at[s] == nil {
				continue
			}
			t := c.at[s]
			if best != nil && best.group != t.group {
				return nil, -1
			}
			if best == nil || (best.dead > 0 && t.dead == 0) || (t.dead == 0 && t.touched > best.touched) {
				best, bs = t, s
			}
		}
	}
	return best, bs
}

// colonyLabels puts a label on the cell row through the middle of each
// colony large enough for it, the largest first, never one over another.
func (m *Map) colonyLabels(cv *canvas) []label {
	c := m.col
	var order []int
	for g, n := range c.count {
		if n > 0 && m.groups[g].live > 0 {
			order = append(order, g)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return c.count[order[i]] > c.count[order[j]] })
	boxes := c.groupBoxes()
	taken := map[int][][2]int{}
	var out []label
	place := func(g, row, x, w int, outside bool) bool {
		if w < 3 || row < 0 || row >= cv.h/2 || x < 0 || x+w > cv.w || overlaps(taken[row], x, x+w) {
			return false
		}
		l, ok := m.newLabel(g, row, x, w)
		if !ok {
			return false
		}
		if outside {
			// Outside its colony a label has no bar: it is text on the
			// background, under or over the colony it names.
			l.bar = background
		}
		taken[row] = append(taken[row], [2]int{x - 1, x + w + 1})
		out = append(out, l)
		return true
	}
	for _, g := range order {
		n := float64(c.count[g])
		mx, my := c.sumX[g]/n+0.5+c.offX[g], c.sumY[g]/n+0.5+c.offY[g]
		px := (mx-c.cx)*c.scale + float64(cv.w)/2
		py := (my-c.cy)*c.scale + float64(cv.h)/2
		grp := m.groups[g]
		full := cell.StringWidth(skyline.Clean(grp.display)) + 1 + cell.StringWidth(skyline.Group(grp.live)) + 2
		b := boxes[g]
		ox, oy := c.offX[g], c.offY[g]
		left := (float64(b[0])+ox-c.cx)*c.scale + float64(cv.w)/2
		right := (float64(b[2]+1)+ox-c.cx)*c.scale + float64(cv.w)/2
		top := (float64(b[1])+oy-c.cy)*c.scale + float64(cv.h)/2
		bottom := (float64(b[3]+1)+oy-c.cy)*c.scale + float64(cv.h)/2
		x := min(max(0, round(px)-full/2), cv.w-full)
		// A colony wide enough holds its label on the row through its
		// middle; a small one has it outside, under it, or else over it.
		if float64(full) <= (right-left)*0.9 && place(g, int(math.Floor(py/2)), x, full, false) {
			continue
		}
		if place(g, int(math.Ceil(bottom/2)), x, full, true) {
			continue
		}
		place(g, int(math.Floor(top/2))-1, x, full, true)
	}
	return out
}

// groupBoxes is the box of the living sites of each colony: min x, min y,
// max x, max y.
func (c *colony) groupBoxes() [][4]int {
	out := make([][4]int, len(c.count))
	for g := range out {
		out[g] = [4]int{c.w, c.h, -1, -1}
	}
	for s, o := range c.owner {
		if o < 0 {
			continue
		}
		x, y := s%c.w, s/c.w
		b := &out[o]
		b[0], b[1], b[2], b[3] = min(b[0], x), min(b[1], y), max(b[2], x), max(b[3], y)
	}
	return out
}

func overlaps(spans [][2]int, a, b int) bool {
	for _, s := range spans {
		if a < s[1] && b > s[0] {
			return true
		}
	}
	return false
}
