// Package cell is the picture the program draws: a grid of character cells,
// each with a rune, a foreground colour and a background colour.
//
// Everything that draws (the skyline, later other scenes) writes into a Grid;
// everything that shows it (the terminal, later a GIF) reads from one.
package cell

import (
	"hash/fnv"
	"math"
	"strings"

	"github.com/mattn/go-runewidth"
)

// RGB is a colour.
type RGB struct{ R, G, B uint8 }

// Cell is one character position. A wide rune (two columns) is stored in its
// first cell; the cell after it has Rune 0 and is not drawn on its own.
type Cell struct {
	Rune   rune
	FG, BG RGB
}

// Grid is a picture of W by H cells.
type Grid struct {
	W, H int
	// Top is the clipping row: rows above it are not drawn. A tower taller
	// than the view is cut there.
	Top   int
	Cells []Cell
}

// A fixed width table, so that results do not depend on the locale of the
// machine: characters of ambiguous width, such as the block elements the
// skyline is built from, count as one column.
var width = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

// Width is the number of columns a rune takes: 0 for combining marks and
// control characters, 2 for wide ones, 1 otherwise.
func Width(r rune) int { return width.RuneWidth(r) }

// StringWidth is the number of columns a string takes.
func StringWidth(s string) int {
	n := 0
	for _, r := range s {
		n += Width(r)
	}
	return n
}

// NewGrid makes a grid of blanks: spaces, white on black.
func NewGrid(w, h int) *Grid {
	w, h = max(w, 0), max(h, 0)
	g := &Grid{W: w, H: h, Cells: make([]Cell, w*h)}
	for i := range g.Cells {
		g.Cells[i] = Cell{Rune: ' ', FG: RGB{255, 255, 255}}
	}
	return g
}

// At returns the cell at x, y, or nil outside the grid.
func (g *Grid) At(x, y int) *Cell {
	if x < 0 || x >= g.W || y < 0 || y >= g.H {
		return nil
	}
	return &g.Cells[y*g.W+x]
}

func (g *Grid) writable(x, y int) bool {
	return x >= 0 && x < g.W && y >= max(g.Top, 0) && y < g.H
}

// detach makes sure a cell is not half of a wide rune: if it is, both halves
// become blanks, so that overwriting one never leaves the other behind.
func (g *Grid) detach(x, y int) {
	c := &g.Cells[y*g.W+x]
	switch {
	case c.Rune == 0:
		c.Rune = ' '
		if x > 0 {
			g.Cells[y*g.W+x-1].Rune = ' '
		}
	case x+1 < g.W && g.Cells[y*g.W+x+1].Rune == 0:
		g.Cells[y*g.W+x+1].Rune = ' '
	}
}

// set writes a rune of width 1 into a cell.
func (g *Grid) set(x, y int, r rune, fg RGB, bg *RGB) {
	g.detach(x, y)
	c := &g.Cells[y*g.W+x]
	c.Rune, c.FG = r, fg
	if bg != nil {
		c.BG = *bg
	}
}

// setWide writes a rune of width 2 into x and x+1.
func (g *Grid) setWide(x, y int, r rune, fg RGB, bg *RGB) {
	g.detach(x, y)
	g.detach(x+1, y)
	for i, rr := range [2]rune{r, 0} {
		c := &g.Cells[y*g.W+x+i]
		c.Rune, c.FG = rr, fg
		if bg != nil {
			c.BG = *bg
		}
	}
}

// Put writes one rune. A nil bg keeps the background of the cell. Writing
// outside the grid or above the clipping row does nothing. A rune of width 0
// is ignored; a rune of width 2 takes two cells, or nothing if it does not
// fit.
func (g *Grid) Put(x, y int, r rune, fg RGB, bg *RGB) {
	switch Width(r) {
	case 1:
		if g.writable(x, y) {
			g.set(x, y, r, fg, bg)
		}
	case 2:
		if g.writable(x, y) && g.writable(x+1, y) {
			g.setWide(x, y, r, fg, bg)
		}
	}
}

// Text writes a string starting at x and returns the column after its last
// rune, so that texts can be chained. Combining marks are dropped. A wide
// rune that does not fit is not drawn, and neither is anything after it. Text
// to the left of the grid is skipped but still counted. Above the clipping
// row nothing is drawn, but the returned column is the same.
func (g *Grid) Text(x, y int, s string, fg RGB, bg *RGB) int {
	for _, r := range s {
		w := Width(r)
		if w == 0 {
			continue
		}
		if x+w > g.W && x >= 0 {
			return x
		}
		if x >= 0 {
			g.Put(x, y, r, fg, bg)
		}
		x += w
	}
	return x
}

// Fill paints a rectangle's background and turns it into blanks. Foreground
// colours are kept.
func (g *Grid) Fill(x, y, w, h int, bg RGB) {
	for yy := max(y, g.Top, 0); yy < min(y+h, g.H); yy++ {
		for xx := max(x, 0); xx < min(x+w, g.W); xx++ {
			g.set(xx, yy, ' ', g.Cells[yy*g.W+xx].FG, &bg)
		}
	}
}

// Lines returns the runes of the grid, row by row, without colours. The
// second half of a wide rune is left out. Trailing spaces are kept.
func (g *Grid) Lines() []string {
	lines := make([]string, g.H)
	var sb strings.Builder
	for y := 0; y < g.H; y++ {
		sb.Reset()
		for x := 0; x < g.W; x++ {
			if r := g.Cells[y*g.W+x].Rune; r != 0 {
				sb.WriteRune(r)
			}
		}
		lines[y] = sb.String()
	}
	return lines
}

// Hash is a fingerprint of the whole picture, runes and colours, for tests
// that compare frames.
func (g *Grid) Hash() uint64 {
	h := fnv.New64a()
	buf := make([]byte, 0, 16)
	for _, c := range g.Cells {
		buf = append(buf[:0],
			byte(c.Rune), byte(c.Rune>>8), byte(c.Rune>>16),
			c.FG.R, c.FG.G, c.FG.B, c.BG.R, c.BG.G, c.BG.B)
		_, _ = h.Write(buf)
	}
	return h.Sum64()
}

// Lerp blends two colours: a at t = 0, b at t = 1. Values beyond that
// extrapolate, and the result is kept in range.
func Lerp(a, b RGB, t float64) RGB {
	mix := func(x, y uint8) uint8 {
		return clamp(float64(x) + (float64(y)-float64(x))*t)
	}
	return RGB{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B)}
}

// Scale makes a colour brighter (k > 1) or darker (k < 1).
func Scale(c RGB, k float64) RGB {
	return RGB{clamp(float64(c.R) * k), clamp(float64(c.G) * k), clamp(float64(c.B) * k)}
}

// clamp truncates to a whole number in 0..255, as an integer conversion does.
func clamp(v float64) uint8 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}
