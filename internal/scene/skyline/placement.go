package skyline

import "math"

// Placement is where each tower stands and how tall it looks. It is state,
// not drawing: it moves a little at every frame, so it is advanced by Update.
const (
	// slotMax is the widest slot a building gets, in columns.
	slotMax = 14.0
	// slotNarrow and slotNarrowFast: how fast the slots narrow when the city
	// outgrows the screen (the second when it overflows by a lot).
	slotNarrow     = 0.94
	slotNarrowFast = 0.85
	// slotOverflow is how much the city may overflow before narrowing fast.
	slotOverflow = 1.08
	// slotWiden: after a demolition, the neighbours take back the space this
	// much per frame, once there is more than slotWidenAbove of it spare.
	slotWiden      = 1.015
	slotWidenAbove = 1.02

	// widthTone: buildings in a district vary in tone and in width, picked
	// from their name, so that they do not look cut from one box.
	slimBit = 9 // the bit of Style that makes a building one column slimmer

	// posEase and heightEase are the share of the distance a tower covers
	// toward its place, or its height, in one frame.
	posEase    = 0.35
	heightEase = 0.45
	// heightSnap: closer than this many floors to its height, a tower is
	// there.
	heightSnap = 1.0 / 16

	// craneSpacing is the number of columns of width one crane gets.
	craneSpacing = 40
	// craneReachMin is the least distance, in columns, between two cranes.
	craneReachMin = 10
)

// SetLayout tells the city the size of the screen: how many floors fit, and
// how much room buildings have. The player calls it when the terminal changes
// size; positions then ease toward the new places over the next frames.
func (c *City) SetLayout(l Layout) {
	c.rawLayout = l
	l = l.with(layoutOpts{avenue: c.scenes.Has(Trees), board: c.hud.Has(Board), calendar: c.hud.Has(Calendar),
		traffic: c.scenes.Has(Traffic), header: c.hud.Has(Header), ticker: c.hud.Has(Ticker)})
	if l.W != c.layout.W || l.H != c.layout.H {
		c.slotSet = false
	}
	c.layout = l
	c.maxFloors = max(2, l.MaxFloors)
}

// Layout is the geometry the city was last given.
func (c *City) Layout() Layout { return c.layout }

// Slot is the width of the space each building gets, in columns.
func (c *City) Slot() float64 { return c.slot }

// Visible returns the buildings that are not empty: the ones with something
// to draw, in display order.
func (c *City) Visible() []*Building {
	var out []*Building
	for _, b := range c.buildings {
		if b.State != Empty {
			out = append(out, b)
		}
	}
	return out
}

// FadeFrames is how many frames a lit window takes to fade.
func (c *City) FadeFrames() int { return c.fadeFrames }

// BuildFrames and DemoFrames are how many frames a construction and a
// demolition last.
func (c *City) BuildFrames() int { return c.buildFrames }

// DemoFrames: see BuildFrames.
func (c *City) DemoFrames() int { return c.demoFrames }

// placeSlots moves the width of a slot toward what fits: quickly narrower
// when the city overflows the screen, slowly wider after a demolition.
func (c *City) placeSlots(n int) float64 {
	avail := math.Max(1, float64(c.layout.W)-2)
	fit := math.Min(slotMax, avail/float64(max(1, n)))
	switch {
	case !c.slotSet:
		c.slot, c.slotSet = fit, true
	case fit < c.slot:
		k := slotNarrow
		if c.slot*float64(n) > avail*slotOverflow {
			k = slotNarrowFast
		}
		c.slot = math.Max(fit, c.slot*k)
	case fit > c.slot*slotWidenAbove:
		c.slot = math.Min(fit, c.slot*slotWiden)
	}
	return c.slot
}

// placeBuildings advances where each tower stands, how tall it looks, which
// sites have a crane, and which windows are still lit.
func (c *City) placeBuildings(frame int) {
	vis := c.Visible()
	n := len(vis)
	// While the camera pulls back, a tower that has not gained a file never
	// grows: it may still be catching up with its height, but a tower rising
	// in the middle of a pull-back reads as a camera that goes the wrong way.
	pulling := c.scale > c.lastScale
	if n > 0 {
		slot := c.placeSlots(n)
		x0 := (float64(c.layout.W) - slot*float64(n)) / 2
		gap := 2
		if slot < 7 {
			gap = 1
		}
		bw := max(1, int(slot)-gap)
		maxCranes := max(1, c.layout.W/craneSpacing)

		var cranes []*Building
		for _, b := range vis {
			if b.State == Build && b.Crane == CraneYes && b.HasX {
				cranes = append(cranes, b)
			}
		}
		for i, b := range vis {
			b.Width = bw
			if bw >= 5 && (b.Style>>slimBit)&1 == 1 {
				b.Width = bw - 1
			}
			tx := x0 + float64(i)*slot + (slot-float64(b.Width))/2
			placed := b.HasX
			if !b.HasX {
				b.X, b.HasX = tx, true
			} else {
				b.X += (tx - b.X) * posEase
			}

			target := 0.0
			if b.State != Demo {
				target = float64(b.Files) * 100 / float64(c.scale)
			}
			next := b.Shown + (target-b.Shown)*heightEase
			if math.Abs(target-next) < heightSnap {
				next = target
			}
			if pulling && placed && b.Files <= b.prevFiles && next > b.Shown {
				next = b.Shown
			}
			b.Shown = next

			if b.State == Build && b.Crane == CraneUnset {
				reach := math.Max(craneReachMin, float64(b.Width+8))
				ok := len(cranes) < maxCranes
				for _, o := range cranes {
					if math.Abs(b.X-o.X) <= reach {
						ok = false
						break
					}
				}
				if ok {
					b.Crane = CraneYes
					cranes = append(cranes, b)
				} else {
					b.Crane = CraneNo
				}
			}
		}
	}
	c.lastScale = c.scale
	for _, b := range c.buildings {
		b.prevFiles = b.Files
		for k, w := range b.Lit {
			if frame-w.Frame > c.fadeFrames {
				delete(b.Lit, k)
			}
		}
	}
}
