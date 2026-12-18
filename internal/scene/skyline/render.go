package skyline

import (
	"math"
	"math/rand/v2"

	"github.com/ctaverna/repolapse/internal/cell"
)

// refFPS is the frame rate the speeds of the scenery were tuned at.
const refFPS = 12

// clock is the frame number as it would be at refFPS frames a second, so that
// the stars, clouds and what falls move at the same speed at any frame rate.
func (c *City) clock(frame int) float64 {
	return float64(frame) * refFPS / float64(max(1, c.fps))
}

// Render draws the city as it is now. It only reads: everything that moves
// was moved by Update, and what depends on the frame number alone (the
// twinkling of the stars, the cars on the street) is a function of it. The
// same state and frame always give the same picture.
func (c *City) Render(frame int) *cell.Grid {
	g := cell.NewGrid(c.layout.W, c.layout.H)
	if g.W < minWidth || g.H < minHeight {
		tooSmall(g)
		return g
	}
	c.drawSky(g, frame)
	c.drawSun(g)
	if c.scenes.Has(Weather) {
		c.drawClouds(g, frame)
	}
	c.drawZoomCue(g, frame)
	c.drawBuildings(g, frame)
	c.drawAvenue(g)
	if c.scenes.Has(Weather) {
		c.drawParticles(g, frame)
	}
	c.drawGround(g, frame)
	c.drawHUD(g, frame)
	return g
}

// Colours of the street.
var (
	asphalt     = cell.RGB{R: 46, G: 46, B: 52}
	lane        = cell.RGB{R: 150, G: 140, B: 90}
	labelStrip  = cell.RGB{R: 20, G: 20, B: 26}
	starLight   = cell.RGB{R: 255, G: 250, B: 225}
	headlight   = cell.RGB{R: 255, G: 240, B: 170}
	moonColor   = cell.RGB{R: 235, G: 235, B: 215}
	sunLow      = cell.RGB{R: 255, G: 140, B: 60}
	sunHigh     = cell.RGB{R: 255, G: 236, B: 150}
	skyCurve    = 1.6  // the horizon colour takes over faster near the ground
	starMinimum = 0.25 // a star dimmer than this is not drawn
)

// Scenery is what the picture has besides the buildings, and does not change:
// stars, from a generator with a fixed seed.
type scenery struct {
	stars     []star
	particles []particle
	clouds    []cloud
}

type star struct {
	x, y  float64 // 0..1 across and down the sky
	phase float64 // where in its twinkle the star starts
	shine float64 // 0..1: how bright, and so how big
}

const (
	starCount = 260
	sceneSeed = 7
)

func newScenery() scenery {
	rng := rand.New(rand.NewPCG(sceneSeed, sceneSeed))
	var s scenery
	for i := 0; i < starCount; i++ {
		s.stars = append(s.stars, star{rng.Float64(), rng.Float64(), rng.Float64() * 2 * math.Pi, rng.Float64()})
	}
	s.particles = newParticles(rng)
	s.clouds = newClouds(rng)
	return s
}

func (c *City) drawSky(g *cell.Grid, frame int) {
	l := c.layout
	zen, hor := c.SkyColors()
	rows := l.Ground
	for y := 0; y < g.H; y++ {
		t := math.Pow(math.Min(1, float64(y)/float64(max(1, rows-1))), skyCurve)
		g.Fill(0, y, g.W, 1, cell.Lerp(zen, hor, t))
	}

	night := 1 - c.Daylight()
	if night <= 0.05 {
		return
	}
	for _, s := range c.scenery.stars {
		x := int(s.x * float64(g.W))
		y := int(s.y * s.y * float64(max(rows-2, 0)))
		twinkle := 0.5 + 0.5*math.Sin(c.clock(frame)*0.3+s.phase)
		k := night * (0.45 + 0.55*twinkle) * (0.5 + s.shine*0.5)
		if k < starMinimum {
			continue
		}
		cellAt := g.At(x, y)
		if cellAt == nil {
			continue
		}
		r := '.'
		switch {
		case s.shine > 0.93:
			r = '*'
		case s.shine > 0.8:
			r = '+'
		case s.shine > 0.3:
			r = '·'
		}
		g.Put(x, y, r, cell.Lerp(cellAt.BG, starLight, k), nil)
	}
}

// drawSun draws the sun by day and the moon by night, on an arc across the
// sky that follows the clock.
func (c *City) drawSun(g *cell.Grid) {
	l := c.layout
	sr, ss := c.Sun()
	top, bottom := float64(l.TopArea+1), float64(l.Base-2)
	hour := mod24(c.SkyHour())

	var p float64
	var col cell.RGB
	shape := [2]string{"▄██▄", "▀██▀"}
	if sr-0.4 <= hour && hour <= ss+0.4 {
		p = (hour - sr + 0.4) / (ss - sr + 0.8)
		col = cell.Lerp(sunLow, sunHigh, math.Sin(p*math.Pi))
	} else {
		p = mod24(hour-ss-0.4) / (24 - (ss - sr) - 0.8)
		col = moonColor
		shape = [2]string{"▄█▀", "▀█▄"}
	}
	x := int(float64(g.W)*0.06 + p*float64(g.W)*0.6)
	y := int(bottom - math.Sin(p*math.Pi)*(bottom-top))
	for dy, row := range shape {
		g.Text(x, y+dy, row, col, nil)
	}
}

// drawGround draws the street with its lane marks and cars, and the strip
// under it where building names go.
func (c *City) drawGround(g *cell.Grid, frame int) {
	l := c.layout
	w := g.W
	if !c.scenes.Has(Traffic) && !l.Legacy {
		// No traffic: no street, only a thin pavement along the towers.
		day := 0.35 + 0.65*c.Daylight()
		g.Fill(0, l.Ground, w, l.Street, cell.Lerp(nightPavement, pavement, day))
		for r := 0; r < l.LabelRows; r++ {
			g.Fill(0, l.Ground+l.Street+r, w, 1, labelStrip)
		}
		return
	}
	g.Fill(0, l.Ground, w, l.Street, asphalt)
	for x := 0; x < w; x++ {
		if (x/3)%2 == 0 {
			// With two lanes the dashes are the low edge of the upper one.
			if l.Street == 1 {
				g.Put(x, l.Ground, '─', lane, nil)
			} else {
				g.Put(x, l.Ground, '▁', lane, nil)
			}
		}
	}
	c.drawTraffic(g, frame)
	for r := 0; r < l.LabelRows; r++ {
		g.Fill(0, l.Ground+l.Street+r, w, 1, labelStrip)
	}
}
