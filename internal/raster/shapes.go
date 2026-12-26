package raster

import (
	"math"
	"slices"
)

// Rect is a rectangle as fractions of a cell: x0, y0, x1, y1.
type Rect [4]float64

// Shape is a character drawn as rectangles, in the colour of the text. An
// Alpha below 1 mixes that colour into the background (the shade characters).
type Shape struct {
	Rects []Rect
	Alpha float64
}

// RightTriangle is the black right-pointing triangle, which the program writes
// for "play" and which Go Mono does not have. It is drawn as a filled
// triangle, see triangleMask. The web player draws it with the font of the
// browser, so it is not in the table of web/painter.js.
const RightTriangle = '\u25b6'

// shapes is the table of drawn symbols. It is the table of web/painter.js,
// with the same numbers, written in the same order of operations: every
// coordinate is a multiple of 1/32, so the arithmetic is exact and a
// rectangle lands on the same pixels in both. A test reads the code points of
// the script and compares them with this table.
var shapes = buildShapes()

func buildShapes() map[rune]Shape {
	m := map[rune]Shape{}
	add := func(code rune, alpha float64, rects ...Rect) { m[code] = Shape{Rects: rects, Alpha: alpha} }

	// Upper half, lower eighths, full block, left eighths, right half.
	add(0x2580, 1, Rect{0, 0, 1, 1.0 / 2})
	for i := 1; i <= 8; i++ {
		add(rune(0x2580+i), 1, Rect{0, 1 - float64(i)/8, 1, 1}) // ▁ … █
	}
	for i := 1; i <= 7; i++ {
		add(rune(0x2588+i), 1, Rect{0, 0, 1 - float64(i)/8, 1}) // ▉ … ▏
	}
	add(0x2590, 1, Rect{1.0 / 2, 0, 1, 1}) // ▐
	add(0x2591, 0.25, Rect{0, 0, 1, 1})    // ░
	add(0x2592, 0.5, Rect{0, 0, 1, 1})     // ▒
	add(0x2593, 0.75, Rect{0, 0, 1, 1})    // ▓
	add(0x2594, 1, Rect{0, 0, 1, 1.0 / 8}) // ▔
	add(0x2595, 1, Rect{7.0 / 8, 0, 1, 1}) // ▕

	// Quadrants: upper left, upper right, lower left, lower right.
	ul := Rect{0, 0, 1.0 / 2, 1.0 / 2}
	ur := Rect{1.0 / 2, 0, 1, 1.0 / 2}
	ll := Rect{0, 1.0 / 2, 1.0 / 2, 1}
	lr := Rect{1.0 / 2, 1.0 / 2, 1, 1}
	add(0x2596, 1, ll)         // ▖
	add(0x2597, 1, lr)         // ▗
	add(0x2598, 1, ul)         // ▘
	add(0x2599, 1, ul, ll, lr) // ▙
	add(0x259a, 1, ul, lr)     // ▚
	add(0x259b, 1, ul, ur, ll) // ▛
	add(0x259c, 1, ul, ur, lr) // ▜
	add(0x259d, 1, ur)         // ▝
	add(0x259e, 1, ur, ll)     // ▞
	add(0x259f, 1, ur, ll, lr) // ▟

	// Box drawing: light and double lines, from the arms each character has.
	// Arms are up, down, left, right: 0 none, 1 light, 2 double.
	box := []struct {
		code rune
		arms [4]int
	}{
		{0x2500, [4]int{0, 0, 1, 1}}, // ─
		{0x2502, [4]int{1, 1, 0, 0}}, // │
		{0x250c, [4]int{0, 1, 0, 1}}, // ┌
		{0x2510, [4]int{0, 1, 1, 0}}, // ┐
		{0x2514, [4]int{1, 0, 0, 1}}, // └
		{0x2518, [4]int{1, 0, 1, 0}}, // ┘
		{0x251c, [4]int{1, 1, 0, 1}}, // ├
		{0x2524, [4]int{1, 1, 1, 0}}, // ┤
		{0x252c, [4]int{0, 1, 1, 1}}, // ┬
		{0x2534, [4]int{1, 0, 1, 1}}, // ┴
		{0x253c, [4]int{1, 1, 1, 1}}, // ┼
		{0x2550, [4]int{0, 0, 2, 2}}, // ═
		{0x2551, [4]int{2, 2, 0, 0}}, // ║
		{0x2554, [4]int{0, 2, 0, 2}}, // ╔
		{0x2557, [4]int{0, 2, 2, 0}}, // ╗
		{0x255a, [4]int{2, 0, 0, 2}}, // ╚
		{0x255d, [4]int{2, 0, 2, 0}}, // ╝
		{0x256c, [4]int{2, 2, 2, 2}}, // ╬
		{0x2574, [4]int{0, 0, 1, 0}}, // ╴
		{0x2575, [4]int{1, 0, 0, 0}}, // ╵
		{0x2576, [4]int{0, 0, 0, 1}}, // ╶
		{0x2577, [4]int{0, 1, 0, 0}}, // ╷
	}
	for _, b := range box {
		var rects []Rect
		for dir, kind := range b.arms {
			if kind != 0 {
				rects = append(rects, arm(kind, dir)...)
			}
		}
		add(b.code, 1, rects...)
	}
	return m
}

// Thickness of a line as a fraction of the cell, and the space between the
// two lines of a double line.
const (
	light = 1.0 / 8
	gap   = 1.0 / 8
)

// The directions of an arm, in the order of the arms of a box character.
const (
	up = iota
	down
	left
	right
)

// arm gives the rectangles of one arm, from the middle of the cell to its
// edge: one for a light line, two for a double one.
func arm(kind, dir int) []Rect {
	thick, offsets := light, []float64{0}
	if kind == 2 {
		thick = light*2 + gap
		offsets = []float64{-(gap + light) / 2, (gap + light) / 2}
	}
	var out []Rect
	for _, off := range offsets {
		switch dir {
		case left:
			y := 0.5 + off
			out = append(out, Rect{0, y - light/2, 0.5 + thick/2, y + light/2})
		case right:
			y := 0.5 + off
			out = append(out, Rect{0.5 - thick/2, y - light/2, 1, y + light/2})
		case up:
			x := 0.5 + off
			out = append(out, Rect{x - light/2, 0, x + light/2, 0.5 + thick/2})
		case down:
			x := 0.5 + off
			out = append(out, Rect{x - light/2, 0.5 - thick/2, x + light/2, 1})
		}
	}
	return out
}

// ShapeFor gives the shape of a character that is drawn as rectangles.
func ShapeFor(r rune) (Shape, bool) {
	s, ok := shapes[r]
	return s, ok
}

// Drawn lists every character drawn as rectangles or as the triangle, in
// order of code point.
func Drawn() []rune {
	out := make([]rune, 0, len(shapes)+1)
	for r := range shapes {
		out = append(out, r)
	}
	out = append(out, RightTriangle)
	slices.Sort(out)
	return out
}

// round is the rounding of JavaScript's Math.round: halves go up.
func round(v float64) int { return int(math.Floor(v + 0.5)) }

// pixels turns a rectangle of fractions into whole pixels of a cell of cw by
// ch, with the edges of the cell exactly on the cell and at least one pixel
// each way, as web/painter.js does.
func (r Rect) pixels(cw, ch int) (x0, y0, x1, y1 int) {
	x0, x1 = round(r[0]*float64(cw)), round(r[2]*float64(cw))
	y0, y1 = round(r[1]*float64(ch)), round(r[3]*float64(ch))
	return x0, y0, max(x1, x0+1), max(y1, y0+1)
}
