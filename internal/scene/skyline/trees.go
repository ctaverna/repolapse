package skyline

import (
	"math"

	"github.com/ctaverna/repolapse/internal/cell"
)

// The avenue is the strip between the towers and the street: a lawn, and on
// it a row of trees that show the season, green in spring and summer, orange
// in autumn, bare and white in winter. The towers stand behind it and the
// street is in front of it, so the trees hide nothing.

const treeSpacing = 7 // columns between two trees

// Colours of the avenue: a lawn along the street, by season (dimmer at night),
// and a pavement behind it that is grey all year, a little lighter under snow.
var (
	lawnSpring = cell.RGB{R: 74, G: 118, B: 62}
	lawnSummer = cell.RGB{R: 50, G: 100, B: 54}
	lawnAutumn = cell.RGB{R: 104, G: 88, B: 52}
	lawnWinter = cell.RGB{R: 206, G: 214, B: 228}
	nightLawn  = cell.RGB{R: 12, G: 16, B: 28}

	pavement      = cell.RGB{R: 112, G: 114, B: 122}
	pavementSnow  = cell.RGB{R: 168, G: 174, B: 186}
	nightPavement = cell.RGB{R: 20, G: 22, B: 32}
)

func (w Weights) lawn() cell.RGB {
	mix := func(f func(cell.RGB) uint8) uint8 {
		return uint8(math.Round(w.Spring*float64(f(lawnSpring)) + w.Summer*float64(f(lawnSummer)) +
			w.Autumn*float64(f(lawnAutumn)) + w.Winter*float64(f(lawnWinter))))
	}
	return cell.RGB{
		R: mix(func(c cell.RGB) uint8 { return c.R }),
		G: mix(func(c cell.RGB) uint8 { return c.G }),
		B: mix(func(c cell.RGB) uint8 { return c.B }),
	}
}

// unit is a stable number from 0 to 1 for a cell of a tree.
func unit(seed uint32, x, y int) float64 {
	h := seed ^ uint32(x)*0x9e3779b1 ^ uint32(y)*0x85ebca6b
	h ^= h >> 15
	h *= 0x2c1b3c6d
	h ^= h >> 12
	h *= 0x297a2d39
	h ^= h >> 15
	return float64(h) / float64(1<<32)
}

// drawAvenue draws the avenue between the towers and the street: a grey
// pavement, a green verge along the street, and trees that grow on the verge
// and rise over the pavement. They are not evenly spaced and not all alike.
// It draws nothing when the screen has no room for an avenue.
func (c *City) drawAvenue(g *cell.Grid) {
	l := c.layout
	if l.Avenue <= 0 {
		return
	}
	w := c.Season()
	day := 0.35 + 0.65*c.Daylight()
	// Two strips side by side: pavement above, lawn below, the lawn the wider
	// when the rows do not divide.
	pave := l.Avenue / 2
	lawn := l.Avenue - pave
	g.Fill(0, l.Base+1, g.W, pave, cell.Lerp(nightPavement, cell.Lerp(pavement, pavementSnow, w.Winter), day))
	g.Fill(0, l.Ground-lawn, g.W, lawn, cell.Lerp(nightLawn, w.lawn(), day))

	// The trees stand on the lawn and rise over the pavement, as far as the
	// first row of the towers.
	tall := l.Avenue
	x := -2
	for i := 0; x < g.W+3; i++ {
		seed := uint32(i)*2654435761 + 1
		x += treeSpacing - 2 + int(unit(seed, 1, 1)*5) // 5 to 9 columns apart
		if unit(seed, 2, 2) < 0.15 {
			continue // a gap
		}
		height := tall
		if tall > 1 && unit(seed, 3, 3) < 0.4 {
			height-- // a smaller tree
		}
		c.drawTree(g, x, l.Ground-1, height, unit(seed, 4, 4) > 0.7, seed, unit(seed, 7, 7), w)
	}
}

// drawTree draws a tree with its trunk on row base and a crown of the given
// height in rows above it (one cell wider on each side of the lowest row when wide), centred on column cx.
func (c *City) drawTree(g *cell.Grid, cx, base, height int, wide bool, seed uint32, shade float64, w Weights) {
	cover := w.leafCover()
	leaf := w.leafColor(shade)
	g.Put(cx, base, '█', trunkWood, nil)
	for row := 0; row < height; row++ {
		y := base - 1 - (height - 1 - row)
		half := 1 + row
		if wide && row == height-1 {
			half++
		}
		for dx := -half; dx <= half; dx++ {
			x := cx + dx
			u := unit(seed, dx, row)
			switch {
			case u < cover:
				r := '█'
				if row == 0 {
					r = '▄'
				}
				col := leaf
				if w.Spring > 0.35 && unit(seed, dx+50, row) < 0.22 {
					col = cell.Lerp(leaf, blossom, w.Spring)
				}
				g.Put(x, y, r, col, nil)
			case w.Winter > 0.25 && row == 0 && u < cover+0.5:
				// Snow on the top of the bare crown.
				g.Put(x, y, '▄', cell.Lerp(branchWood, snowWhite, w.Winter), nil)
			default:
				g.Put(x, y, branchRune(dx), cell.Lerp(leaf, branchWood, 0.5), nil)
			}
		}
	}
}

// branchRune is a twig of a bare crown: leaning out on both sides.
func branchRune(dx int) rune {
	switch {
	case dx < 0:
		return '\\'
	case dx > 0:
		return '/'
	}
	return '|'
}
