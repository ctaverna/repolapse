package skyline

import (
	"strings"

	"github.com/ctaverna/repolapse/internal/cell"
)

// A roof is a silhouette made of whole blocks, standing on a slab that is
// part of the tower. It has six shapes, picked from the tower's name:
//
//	0  flat, with a small rooftop unit
//	1  antenna mast, with a blinking beacon on a tall tower
//	2  stepped crown: tiers, each narrower than the one below
//	3  penthouse, with a smaller block on it
//	4  sloped crown: tiers with cut corners, in the colour of the tower
//	5  telecom mast with cross arms, on a small base
//
// The slab is the row just above the top floor. A tower's height is not a whole
// number of rows, so the top row of its body is a partial block; the slab
// takes the rest of that row, so the roof is always joined to the tower and
// never floats above it. It is thicker when the top row is only a little
// filled, and thinner when it is nearly full, so it is a cornice that gives
// way as the tower grows, and the picture stays smooth.

// roofRole says what a piece of roof is made of, which picks its colour.
type roofRole uint8

const (
	roleBody   roofRole = iota // the colour of the tower, a little darker
	roleLight                  // the colour of the tower, lighter
	roleSteel                  // masts and units
	roleBeacon                 // the red light on a mast; blinks
)

// roofPiece is a run of blocks of the roof: Row is how many rows above the slab
// (the slab itself is row 0), X how many columns from the left of the tower.
type roofPiece struct {
	Row, X int
	Text   string
	Role   roofRole
}

// tall tower threshold: see tallShare in buildings.go.
const roofKinds = 6

func rep(s string, n int) string { return strings.Repeat(s, max(n, 0)) }

// roofPieces gives the pieces of a roof of the given kind (0 to 5) on a tower
// of wd columns. A tall tower gets a taller mast. variant (0 to 2) moves
// things from one side to the other, so that two towers with the same kind do
// not look the same. Every piece lies within the width of the tower, and
// every piece above the first row rests on one below it.
func roofPieces(kind, wd int, tall bool, variant int) []roofPiece {
	if wd < 1 {
		return nil
	}
	mid := wd / 2
	if variant == 1 && wd%2 == 0 {
		mid = wd/2 - 1
	}
	switch kind % roofKinds {
	case 0: // flat, with a unit
		if wd < 4 {
			return nil
		}
		x := 1
		switch variant {
		case 1:
			x = (wd - 2) / 2
		case 2:
			x = wd - 3
		}
		out := []roofPiece{{1, x, "▄▄", roleSteel}}
		if wd >= 8 {
			out = append(out, roofPiece{1, wd - 2 - x, "▄", roleSteel})
		}
		return out
	case 1: // antenna
		h := 2
		if tall {
			h = 4
		}
		var out []roofPiece
		for r := 1; r < h; r++ {
			out = append(out, roofPiece{r, mid, "│", roleSteel})
		}
		out = append(out, roofPiece{h, mid, "╷", roleSteel})
		if tall {
			out = append(out, roofPiece{h + 1, mid, "•", roleBeacon})
		}
		return out
	case 2: // stepped crown
		if wd < 4 {
			return []roofPiece{{1, 0, rep("▄", wd), roleBody}}
		}
		var out []roofPiece
		top := 0
		for t := 1; t <= 3; t++ {
			w := wd - 2*t
			if w < 2 {
				break
			}
			role := roleLight
			if t == 1 {
				role = roleBody
			}
			out = append(out, roofPiece{t, t, rep("█", w), role})
			top = t
		}
		if tall && top > 0 {
			out = append(out, roofPiece{top + 1, mid, "│", roleSteel})
		}
		return out
	case 3: // penthouse
		if wd < 4 {
			return []roofPiece{{1, 0, rep("█", wd), roleBody}}
		}
		pw := max(2, wd/2)
		x := 1
		switch variant {
		case 1:
			x = (wd - pw) / 2
		case 2:
			x = wd - pw - 1
		}
		out := []roofPiece{{1, x, rep("█", pw), roleBody}}
		if pw >= 3 {
			out = append(out, roofPiece{2, x + 1, rep("▄", pw-2), roleLight})
		}
		return out
	case 4: // sloped crown
		if wd < 4 {
			return []roofPiece{{1, 0, rep("▄", wd), roleBody}}
		}
		var out []roofPiece
		top := 0
		for t := 1; t <= 3; t++ {
			w := wd - 2*t
			if w < 2 {
				break
			}
			role := roleBody
			if t > 1 {
				role = roleLight
			}
			out = append(out, roofPiece{t, t, chamfered(w), role})
			top = t
		}
		if tall && top > 0 {
			out = append(out, roofPiece{top + 1, mid, "│", roleSteel})
		}
		return out
	default: // telecom mast
		h := 4
		if tall {
			h = 6
		}
		out := []roofPiece{}
		if wd >= 4 {
			out = append(out, roofPiece{1, max(0, mid-1), "▄▄", roleSteel})
		} else {
			out = append(out, roofPiece{1, mid, "│", roleSteel})
		}
		for r := 2; r < h; r++ {
			if r == 3 && wd >= 3 && mid >= 1 && mid+1 < wd {
				out = append(out, roofPiece{r, mid - 1, "─┼─", roleSteel})
				continue
			}
			out = append(out, roofPiece{r, mid, "│", roleSteel})
		}
		out = append(out, roofPiece{h, mid, "╷", roleSteel})
		if tall {
			out = append(out, roofPiece{h + 1, mid, "•", roleBeacon})
		}
		return out
	}
}

// chamfered is a run of w blocks with its top corners cut: a slope up from
// each side.
func chamfered(w int) string {
	switch {
	case w >= 3:
		return "▟" + rep("█", w-2) + "▙"
	case w == 2:
		return "▟▙"
	}
	return "▄"
}

// Colours of what is on a roof.
var (
	steelBase = cell.RGB{R: 200, G: 200, B: 210}
	beacon    = cell.RGB{R: 255, G: 60, B: 60}
)

// roofPalette is the colours of one tower's roof.
type roofPalette struct {
	slab  cell.RGB
	body  cell.RGB
	light cell.RGB
	steel cell.RGB
}

func newRoofPalette(body cell.RGB, lk float64) roofPalette {
	return roofPalette{
		slab:  cell.Scale(body, 0.7),
		body:  cell.Scale(body, 0.88),
		light: cell.Scale(body, 1.12),
		steel: cell.Scale(steelBase, lk),
	}
}

func (p roofPalette) color(r roofRole) cell.RGB {
	switch r {
	case roleLight:
		return p.light
	case roleSteel:
		return p.steel
	case roleBeacon:
		return beacon
	}
	return p.body
}

// drawRoof draws the roof of a tower: the slab, joined to the top row of the
// body, and the shape on it. whole is the number of whole floors and eighths
// how full the top row is, from 0 to 7.
func (c *City) drawRoof(g *cell.Grid, b *Building, left, base, whole, eighths int, body cell.RGB, lk float64, frame int) {
	pal := newRoofPalette(body, lk)
	wd := b.Width
	row := base - whole
	if eighths > 0 {
		for x := 0; x < wd; x++ {
			g.Put(left+x, row, partialBlocks[eighths-1], body, &pal.slab)
		}
	} else {
		g.Fill(left, row, wd, 1, pal.slab)
	}
	tall := b.Shown >= float64(c.maxFloors)*tallShare
	blink := frame%max(2, c.fps) < max(1, c.fps/2)
	for _, p := range roofPieces(int(b.Style%roofKinds), wd, tall, int((b.Style>>12)%3)) {
		if p.Role == roleBeacon && !blink {
			continue
		}
		g.Text(left+p.X, row-p.Row, p.Text, pal.color(p.Role), nil)
	}
}
