package territory

import "math"

// Colonies whose files change in the same commits pull each other, and every
// colony pushes away the ones near it that it is not tied to: each colony
// moves, a site at a time, along the sum of these forces. Moving keeps the rule that two colonies never touch,
// so a move that would break it is not made.
const (
	// affinityHalfLife is the half-life, in days of history, of what two
	// territories changed together.
	affinityHalfLife = 60.0
	// maxShared is the most territories a commit may touch and still count
	// as tying them: a commit over the whole tree says nothing.
	maxShared = 8
	// moveSeconds is how often a colony may move one site.
	moveSeconds = 0.2
	// minPull is the least pull, from 0 to 1, that moves a colony.
	minPull = 0.25
	// closeEnough: a colony stops being pulled by another when their
	// centres are this many times the sum of their radii apart.
	closeEnough = 1.6
	// tieHalf is the tie, in shared commits (decayed), that pulls with half
	// its share: weaker ties pull less.
	tieHalf = 3.0
	// repelReach is how far, as times the sum of their radii, colonies
	// push each other away, and repelStrength how hard at contact.
	repelReach    = 2.2
	repelStrength = 0.9
	// A quiet colony pushes and is pushed harder and farther: quietReach
	// and quietPush are added to the reach and the strength at no vitality.
	quietReach = 1.5
	quietPush  = 0.8
	// workPull is how hard the centre of the work draws a colony at full
	// vitality, workPush how hard it sends one with none away.
	workPull = 0.45
	workPush = 0.35
	// wander is how far a busy colony's force strays, at full vitality, and
	// wanderSeconds how long its stray takes to change.
	wander        = 0.5
	wanderSeconds = 3.0
	// dishStart is how far out, as a share of the dish, a colony's centre
	// starts to be drawn back toward the middle, and dishPull how hard it
	// is drawn at the edge.
	dishStart = 0.55
	dishPull  = 0.8
	// The current (see stir). The dish turns with a strength up to
	// turnStrength, changing over turnSeconds. eddies eddies wander over it,
	// each going round in about eddySeconds*2*pi, reaching eddyReach of
	// the dish, turning colonies up to eddyStrength, and breathing in and
	// out every eddyBreathSeconds. A colony with no vitality feels
	// stirQuiet of the current.
	turnStrength      = 0.45
	turnSeconds       = 8.0
	eddies            = 2
	eddySeconds       = 6.0
	eddyReach         = 0.5
	eddyStrength      = 0.7
	eddyBreathSeconds = 9.0
	stirQuiet         = 0.4
	// minTie is the least tie, as a share of a colony's strongest, that
	// pulls it: weak ties would draw every colony into one heap.
	minTie = 0.35
	// moveGap is the empty sites a moving colony keeps from the others, one
	// more than growth keeps (growGap), so that colonies drawn together
	// stay apart.
	moveGap = 3
)

// affinity holds what the territories changed together, decayed with time.
type affinity struct {
	v   [][]float64
	day float64
}

func newAffinity(n int) *affinity {
	a := &affinity{v: make([][]float64, n)}
	for i := range a.v {
		a.v[i] = make([]float64, n)
	}
	return a
}

// add counts a commit that touched the groups in set, on a day.
func (a *affinity) add(set []int, day float64) {
	if len(set) < 2 || len(set) > maxShared {
		return
	}
	if day > a.day {
		k := math.Exp2(-(day - a.day) / affinityHalfLife)
		for _, row := range a.v {
			for j := range row {
				row[j] *= k
			}
		}
		a.day = day
	}
	w := 1 / float64(len(set)-1)
	for _, i := range set {
		for _, j := range set {
			if i != j {
				a.v[i][j] += w
			}
		}
	}
}

// attract moves each colony one site along its force, at most once every
// moveSeconds. Between two moves the drawing glides the colony from where it
// was to where it is, at an even pace.
func (m *Map) attract(frame int) {
	c := m.col
	if c == nil || m.aff == nil || !m.scenery.Has(Motion) {
		return
	}
	every := max(1, int(math.Round(moveSeconds*float64(m.fps))))
	glide := 1 / float64(every)
	for g := range c.offX {
		c.offX[g] = toward0(c.offX[g], glide)
		c.offY[g] = toward0(c.offY[g], glide)
	}
	if frame%every != 0 {
		return
	}
	for g := range m.groups {
		if c.count[g] == 0 {
			continue
		}
		fx, fy := m.pull(g)
		// A busy colony wanders a little, as a noise of time says, so
		// that it never quite settles.
		if v := m.Vitality(g); v > 0 {
			t := float64(frame) / float64(m.fps) / wanderSeconds
			fx += wander * v * (2*noise3(float64(g)*7.3, 0.5, t, 5) - 1)
			fy += wander * v * (2*noise3(float64(g)*7.3, 9.5, t, 6) - 1)
		}
		sx, sy := m.stir(g, float64(frame)/float64(m.fps))
		fx, fy = fx+sx, fy+sy
		if math.Hypot(fx, fy) < minPull {
			continue
		}
		dx, dy := step(fx), step(fy)
		if math.Abs(fx) < 0.4*math.Abs(fy) {
			dx = 0
		}
		if math.Abs(fy) < 0.4*math.Abs(fx) {
			dy = 0
		}
		switch {
		case m.shift(g, dx, dy):
		case dx != 0 && dy != 0 && m.shift(g, dx, 0):
		case dx != 0 && dy != 0 && m.shift(g, 0, dy):
		default:
			// Blocked: slide sideways, keeping to the side it went last, so
			// that it goes round what is in the way instead of rocking.
			ox, oy := -dy*m.side[g], dx*m.side[g]
			if !m.shift(g, ox, oy) {
				m.side[g] = -m.side[g]
				m.shift(g, -ox, -oy)
			}
		}
	}
}

// toward0 moves v toward 0 by d, without passing it.
func toward0(v, d float64) float64 {
	switch {
	case v > d:
		return v - d
	case v < -d:
		return v + d
	}
	return 0
}

func step(v float64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// pull is the force on a colony, its length from 0 to 1, from the state of
// the map alone:
//
//   - the colonies it is tied to pull it toward them, each by its tie, until
//     it lies next to them;
//   - every colony near it pushes it away, the less the more they are tied,
//     and a quiet colony pushes and is pushed harder and farther, so that
//     what nobody touches drifts out to the edges;
//   - the centre of the work (the centres of the colonies, weighted by their
//     vitality) draws busy colonies in and sends quiet ones away from it.
//
// As vitality comes and goes, the forces change, and the map keeps moving.
func (m *Map) pull(g int) (float64, float64) {
	fx, fy := m.pairForce(g)
	wx, wy := m.workForce(g)
	ex, ey := m.dishForce(g)
	fx, fy = fx+wx+ex, fy+wy+ey
	if n := math.Hypot(fx, fy); n > 1 {
		fx, fy = fx/n, fy/n
	}
	return fx, fy
}

// pairForce is the pull of the ties and the push of the near colonies.
func (m *Map) pairForce(g int) (float64, float64) {
	c := m.col
	row := m.aff.v[g]
	vg := m.Vitality(g)
	quiet := 1 - vg
	strongest := 0.0
	for h, v := range row {
		if h != g && c.count[h] > 0 {
			strongest = max(strongest, v)
		}
	}
	gx, gy := c.sumX[g]/float64(c.count[g]), c.sumY[g]/float64(c.count[g])
	rg := math.Sqrt(float64(c.count[g]) / math.Pi)
	var fx, fy float64
	for h, v := range row {
		if h == g || c.count[h] == 0 {
			continue
		}
		hx, hy := c.sumX[h]/float64(c.count[h]), c.sumY[h]/float64(c.count[h])
		d := math.Hypot(hx-gx, hy-gy)
		if d < 1e-9 {
			continue
		}
		ux, uy := (hx-gx)/d, (hy-gy)/d
		reach := rg + math.Sqrt(float64(c.count[h])/math.Pi)
		// The tie, from 0 to 1: its share of the strongest, and how strong
		// it is in itself, so that a tie that has faded pulls little.
		k := 0.0
		if strongest > 1e-6 && v >= minTie*strongest {
			k = v / strongest * v / (v + tieHalf)
		}
		if k > 0 && d > closeEnough*reach {
			fx += k * ux
			fy += k * uy
		}
		// Two quiet colonies keep farther apart, and push harder.
		q := (quiet + 1 - m.Vitality(h)) / 2
		if r := (repelReach + quietReach*q) * reach; d < r {
			push := (repelStrength + quietPush*q) * (1 - d/r) * (1 - k)
			fx -= push * ux
			fy -= push * uy
		}
	}
	return fx, fy
}

// workForce draws a busy colony toward the centre of the work and sends a
// quiet one away from it.
func (m *Map) workForce(g int) (float64, float64) {
	c := m.col
	wx, wy, ok := m.workCentre()
	if !ok {
		return 0, 0
	}
	gx, gy := c.sumX[g]/float64(c.count[g]), c.sumY[g]/float64(c.count[g])
	d := math.Hypot(wx-gx, wy-gy)
	if d <= math.Sqrt(float64(c.count[g])/math.Pi) {
		return 0, 0
	}
	vg := m.Vitality(g)
	k := workPull*vg - workPush*(1-vg)
	return k * (wx - gx) / d, k * (wy - gy) / d
}

// stir is the current that keeps the dish from settling, at a time in
// seconds of replay. The whole dish turns, slowly, one way and then the
// other as a noise of time says; and eddies wander over it, each one
// turning the colonies near it round its centre and, as it breathes, now
// drawing them in and now throwing them out. The current pushes busy
// colonies more than quiet ones.
func (m *Map) stir(g int, sec float64) (float64, float64) {
	c := m.col
	gx, gy := c.sumX[g]/float64(c.count[g])+0.5, c.sumY[g]/float64(c.count[g])+0.5
	hw, hh := float64(c.w)/2, float64(c.h)/2
	weight := stirQuiet + (1-stirQuiet)*m.Vitality(g)
	var fx, fy float64
	// The turn of the whole dish.
	if dx, dy := gx-hw, gy-hh; math.Hypot(dx, dy) > 1e-9 {
		d := math.Hypot(dx, dy)
		k := turnStrength * (2*noise3(0.5, 0.5, sec/turnSeconds, 7) - 1)
		fx += k * -dy / d
		fy += k * dx / d
	}
	// The eddies.
	for e := 0; e < eddies; e++ {
		t := sec / eddySeconds
		ex := hw + 0.55*hw*math.Sin(t*(1+0.37*float64(e))+float64(e)*2.1)
		ey := hh + 0.55*hh*math.Cos(t*(0.8+0.29*float64(e))+float64(e)*1.3)
		dx, dy := gx-ex, gy-ey
		// Distance in shares of the dish, so that an eddy is round on it.
		r := math.Hypot(dx/hw, dy/hh)
		if r >= eddyReach || r < 1e-9 {
			continue
		}
		d := math.Hypot(dx, dy)
		near := 1 - r/eddyReach
		spin := 1.0
		if e%2 == 1 {
			spin = -1
		}
		breath := math.Sin(2*math.Pi*sec/eddyBreathSeconds + float64(e)*math.Pi)
		fx += eddyStrength * near * (spin*-dy/d - 0.6*breath*dx/d)
		fy += eddyStrength * near * (spin*dx/d - 0.6*breath*dy/d)
	}
	return weight * fx, weight * fy
}

// dishForce draws a colony near the edge of the dish back toward the middle,
// softly, so that colonies pushed out do not press flat against it.
func (m *Map) dishForce(g int) (float64, float64) {
	c := m.col
	gx, gy := c.sumX[g]/float64(c.count[g])+0.5, c.sumY[g]/float64(c.count[g])+0.5
	r := c.dish(gx, gy)
	if r <= dishStart {
		return 0, 0
	}
	mx, my := float64(c.w)/2-gx, float64(c.h)/2-gy
	d := math.Hypot(mx, my)
	if d < 1e-9 {
		return 0, 0
	}
	k := dishPull * math.Min(1, (r-dishStart)/(1-dishStart))
	return k * mx / d, k * my / d
}

// workCentre is the centre of the work: the centres of the colonies weighted
// by their vitality, with ok false when nothing is busy.
func (m *Map) workCentre() (x, y float64, ok bool) {
	c := m.col
	var sx, sy, sw float64
	for g, n := range c.count {
		if n == 0 {
			continue
		}
		v := m.Vitality(g)
		sx += v * c.sumX[g] / float64(n)
		sy += v * c.sumY[g] / float64(n)
		sw += v
	}
	if sw < 1e-6 {
		return 0, 0, false
	}
	return sx / sw, sy / sw, true
}

// shift moves a whole colony by dx, dy sites, if every site it would take is
// in the plane and free for it. Its seed moves with it.
func (m *Map) shift(g, dx, dy int) bool {
	c := m.col
	if dx == 0 && dy == 0 {
		return false
	}
	var ts []*tile
	for _, t := range m.groups[g].tiles {
		if t.site >= 0 {
			ts = append(ts, t)
		}
	}
	if len(ts) == 0 {
		return false
	}
	for _, t := range ts {
		x, y := t.site%c.w+dx, t.site/c.w+dy
		if x < 0 || y < 0 || x >= c.w || y >= c.h || !c.inDish(x, y) {
			return false
		}
		if !c.freeFor(y*c.w+x, g) {
			return false
		}
	}
	for _, t := range ts {
		c.release(t.site, g)
	}
	for _, t := range ts {
		t.site += dx + dy*c.w
		c.occupy(t.site, g)
		c.at[t.site] = t
	}
	if sx, sy := c.seeds[g]%c.w+dx, c.seeds[g]/c.w+dy; sx >= 0 && sy >= 0 && sx < c.w && sy < c.h {
		c.seeds[g] = sy*c.w + sx
	}
	// Drawn where it was, it glides to where it is.
	c.offX[g] = math.Max(-2, math.Min(2, c.offX[g]-float64(dx)))
	c.offY[g] = math.Max(-2, math.Min(2, c.offY[g]-float64(dy)))
	clear(c.edge[g])
	for _, t := range ts {
		c.neighbours4(t.site, func(n int) {
			if c.owner[n] < 0 {
				c.edge[g][n] = struct{}{}
			}
		})
	}
	return true
}

// freeFor tells whether a site may hold a site of g while g moves: free or
// already g's, and with nothing of another group within moveGap sites.
func (c *colony) freeFor(s, g int) bool {
	if o := c.owner[s]; o >= 0 && int(o) != g {
		return false
	}
	x, y := s%c.w, s/c.w
	for dy := -moveGap; dy <= moveGap; dy++ {
		for dx := -moveGap; dx <= moveGap; dx++ {
			n := c.siteAt(x+dx, y+dy)
			if n >= 0 && c.owner[n] >= 0 && int(c.owner[n]) != g {
				return false
			}
		}
	}
	return true
}

// release and occupy take a site from a group and give it one, keeping the
// counts of rows, columns and centres.
func (c *colony) release(s, g int) {
	c.owner[s], c.at[s] = -1, nil
	x, y := s%c.w, s/c.w
	c.rows[y]--
	c.cols[x]--
	c.sumX[g] -= float64(x)
	c.sumY[g] -= float64(y)
	c.count[g]--
}

func (c *colony) occupy(s, g int) {
	c.owner[s] = int32(g)
	x, y := s%c.w, s/c.w
	c.rows[y]++
	c.cols[x]++
	c.sumX[g] += float64(x)
	c.sumY[g] += float64(y)
	c.count[g]++
}
