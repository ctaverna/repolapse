package skyline

import (
	"math"
	"math/rand/v2"

	"github.com/ctaverna/repolapse/internal/cell"
)

// The weather follows the season. Summer is clear. Spring has rain, autumn
// leaves, winter snow, and the three have clouds, more of them the colder the
// season. Where each piece and each cloud is, is a function of the frame
// alone, so the same state and frame give the same picture.

const (
	particleCount = 240
	cloudCount    = 7
	// weatherStart is the weight a season must reach for its weather to
	// start; it comes in more and more until the season is at its fullest.
	weatherStart = 0.45
)

type particle struct {
	x     float64 // 0..1 across the screen
	phase float64 // 0..1: where in its fall it starts, and in its sway
	speed float64 // rows per frame
	sway  float64 // columns it drifts to each side
	rank  float64 // 0..1: the pieces with a low rank fall first
}

type cloud struct {
	x     float64 // 0..1: where it starts across the screen
	row   int     // rows under the header
	speed float64 // columns per frame
	wide  bool
	rank  float64
}

var (
	rainColor  = cell.RGB{R: 150, G: 190, B: 255}
	leafFall   = cell.RGB{R: 232, G: 120, B: 40}
	cloudDay   = cell.RGB{R: 238, G: 240, B: 246}
	cloudNight = cell.RGB{R: 52, G: 58, B: 84}
)

func newParticles(rng *rand.Rand) []particle {
	ps := make([]particle, particleCount)
	for i := range ps {
		ps[i] = particle{
			x:     rng.Float64(),
			phase: rng.Float64(),
			speed: 0.05 + 0.1*rng.Float64(),
			sway:  1 + 3*rng.Float64(),
			rank:  (float64(i) + rng.Float64()) / particleCount,
		}
	}
	return ps
}

func newClouds(rng *rand.Rand) []cloud {
	cs := make([]cloud, cloudCount)
	for i := range cs {
		cs[i] = cloud{
			x:     (float64(i) + rng.Float64()) / cloudCount,
			row:   (i * 2) % 5,
			speed: 0.03 + 0.05*rng.Float64(),
			wide:  rng.IntN(2) == 0,
			rank:  (float64(i) + 0.5) / cloudCount,
		}
	}
	return cs
}

// Forecast is what the sky does now.
type Forecast struct {
	// Amount is how much falls, from 0 (nothing) to 1.
	Amount float64
	// Piece is what falls, Color its colour, Speed how fast it falls compared
	// with a leaf and Sway how much it drifts sideways, compared with a leaf.
	Piece rune
	Color cell.RGB
	Speed float64
	Sway  float64
	// Low is true for what falls only near the ground, from the trees: the
	// leaves.
	Low bool
	// Clouds is how cloudy it is, from 0 (clear) to 1.
	Clouds float64
}

// weather tells what the sky does in the season.
func (w Weights) weather() Forecast {
	best, kind := w.Spring, 'p'
	if w.Autumn > best {
		best, kind = w.Autumn, 'a'
	}
	if w.Winter > best {
		best, kind = w.Winter, 'w'
	}
	if w.Summer >= best || best < weatherStart {
		return Forecast{}
	}
	a := (best - weatherStart) / (1 - weatherStart)
	switch kind {
	case 'p':
		return Forecast{Amount: a, Piece: '|', Color: rainColor, Speed: 5, Sway: 0, Clouds: 0.6 * a}
	case 'a':
		return Forecast{Amount: a, Piece: ',', Color: leafFall, Speed: 1, Sway: 1, Low: true, Clouds: 0.8 * a}
	}
	return Forecast{Amount: a, Piece: '*', Color: snowWhite, Speed: 0.8, Sway: 1, Clouds: a}
}

// box is a cloud on the screen: its top-left cell, its width and its two
// rows.
type box struct {
	x, y, n     int
	top, bottom string
}

func (b box) holds(x, y int) bool { return x >= b.x && x < b.x+b.n && y >= b.y && y < b.y+2 }

// cloudBoxes tells where the clouds are in a frame. They drift slowly across
// the sky.
func (c *City) cloudBoxes(w, frame int) []box {
	wt := c.Season().weather()
	if wt.Clouds <= 0 {
		return nil
	}
	l := c.layout
	var out []box
	for _, cl := range c.scenery.clouds {
		if cl.rank > wt.Clouds {
			continue
		}
		y := l.TopArea + 1 + cl.row*2
		if y+1 >= l.Base-3 {
			continue
		}
		b := box{y: y, n: 7, top: " ▄███▄ ", bottom: "███████"}
		if cl.wide {
			b.n, b.top, b.bottom = 10, "  ▄███▄▄  ", "██████████"
		}
		span := float64(w + b.n)
		b.x = int(math.Mod(cl.x*span+cl.speed*c.clock(frame), span)) - b.n
		out = append(out, b)
	}
	return out
}

// drawParticles draws what falls over the city, down to the street. It falls
// from the clouds and never over them: snow on a white cloud is not seen.
func (c *City) drawParticles(g *cell.Grid, frame int) {
	wt := c.Season().weather()
	l := c.layout
	top, rows := 0, l.Ground
	share := 1.0
	if wt.Low {
		// Leaves come off the trees and fall to the street: the rows of the
		// avenue and the lowest floors, not the whole sky.
		top = max(0, l.Base-3)
		rows = l.Ground - top
		share = 0.4
	}
	if wt.Amount <= 0 || rows < 1 {
		return
	}
	clouds := c.cloudBoxes(g.W, frame)
	for _, p := range c.scenery.particles {
		if p.rank > wt.Amount*share {
			continue
		}
		y := top + int(math.Mod(p.phase*float64(rows)+p.speed*wt.Speed*c.clock(frame), float64(rows)))
		x := int(p.x*float64(g.W) + wt.Sway*p.sway*math.Sin(c.clock(frame)*0.07+p.phase*2*math.Pi))
		hidden := false
		for _, b := range clouds {
			if b.holds(x, y) {
				hidden = true
				break
			}
		}
		if !hidden {
			putPiece(g, x, y, wt.Piece, wt.Color)
		}
	}
}

// drawClouds draws the clouds behind the towers. They are dark at night.
func (c *City) drawClouds(g *cell.Grid, frame int) {
	col := cell.Lerp(cloudNight, cloudDay, c.Daylight())
	for _, b := range c.cloudBoxes(g.W, frame) {
		for i, row := range []string{b.top, b.bottom} {
			for dx, r := range []rune(row) {
				if r != ' ' {
					g.Put(b.x+dx, b.y+i, r, col, nil)
				}
			}
		}
	}
}

// putPiece draws a piece of weather on a cell without spoiling what is under
// it. On the sky, a star or a blank it just takes the cell. On a solid block
// (a wall, a crown of leaves) the background is the colour of the block, so
// the piece is drawn on that. On anything else, such as a half block or a
// twig, there is no right background and the piece is not drawn.
func putPiece(g *cell.Grid, x, y int, r rune, col cell.RGB) {
	under := g.At(x, y)
	if under == nil {
		return
	}
	switch under.Rune {
	case ' ', '.', '·', '+', '*':
		g.Put(x, y, r, col, nil)
	case '█':
		bg := under.FG
		g.Put(x, y, r, col, &bg)
	}
}
