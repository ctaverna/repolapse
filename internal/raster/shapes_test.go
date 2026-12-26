package raster

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// cellSizes are the sizes of cells a layout can give, with odd and even widths.
var cellSizes = [][2]int{{8, 16}, {9, 18}, {10, 20}, {11, 22}, {12, 24}, {21, 42}, {24, 48}}

// coverage is the pixels a shape paints in a cell of cw by ch.
func coverage(sh Shape, cw, ch int) [][]bool {
	px := make([][]bool, ch)
	for y := range px {
		px[y] = make([]bool, cw)
	}
	for _, r := range sh.Rects {
		x0, y0, x1, y1 := r.pixels(cw, ch)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px[y][x] = true
			}
		}
	}
	return px
}

// edge is the pixels on one side of a cell: 0 up, 1 down, 2 left, 3 right.
func edge(px [][]bool, side int) []bool {
	var out []bool
	switch side {
	case 0:
		out = slices.Clone(px[0])
	case 1:
		out = slices.Clone(px[len(px)-1])
	case 2:
		for _, row := range px {
			out = append(out, row[0])
		}
	case 3:
		for _, row := range px {
			out = append(out, row[len(row)-1])
		}
	}
	return out
}

func TestShapesStayInTheirCell(t *testing.T) {
	for _, size := range cellSizes {
		cw, ch := size[0], size[1]
		for r, sh := range shapes {
			for _, rc := range sh.Rects {
				x0, y0, x1, y1 := rc.pixels(cw, ch)
				if x0 < 0 || y0 < 0 || x1 > cw || y1 > ch || x1 <= x0 || y1 <= y0 {
					t.Errorf("%U at %dx%d: %d,%d to %d,%d", r, cw, ch, x0, y0, x1, y1)
				}
			}
		}
	}
}

func TestBlocksFillTheCellExactly(t *testing.T) {
	for _, size := range cellSizes {
		cw, ch := size[0], size[1]
		all := func(r rune) [][]bool { return coverage(shapes[r], cw, ch) }
		count := func(px [][]bool) (n int) {
			for _, row := range px {
				for _, on := range row {
					if on {
						n++
					}
				}
			}
			return n
		}
		if n := count(all(0x2588)); n != cw*ch {
			t.Errorf("%dx%d: the full block covers %d of %d pixels", cw, ch, n, cw*ch)
		}
		// Upper half and lower half meet, left half and right half meet, with no
		// gap and no overlap.
		for _, pair := range [][2]rune{{0x2580, 0x2584}, {0x258c, 0x2590}} {
			a, b := all(pair[0]), all(pair[1])
			for y := range a {
				for x := range a[y] {
					if a[y][x] && b[y][x] {
						t.Errorf("%dx%d: %U and %U overlap at %d,%d", cw, ch, pair[0], pair[1], x, y)
					}
					if !a[y][x] && !b[y][x] {
						t.Errorf("%dx%d: %U and %U leave a gap at %d,%d", cw, ch, pair[0], pair[1], x, y)
					}
				}
			}
		}
		// The four quadrants together are the full block.
		var sum [][]bool
		for _, r := range []rune{0x2598, 0x259d, 0x2596, 0x2597} {
			px := all(r)
			if sum == nil {
				sum = make([][]bool, ch)
				for y := range sum {
					sum[y] = make([]bool, cw)
				}
			}
			for y := range px {
				for x := range px[y] {
					if px[y][x] && sum[y][x] {
						t.Errorf("%dx%d: quadrants overlap at %d,%d", cw, ch, x, y)
					}
					sum[y][x] = sum[y][x] || px[y][x]
				}
			}
		}
		if n := count(sum); n != cw*ch {
			t.Errorf("%dx%d: the quadrants cover %d of %d pixels", cw, ch, n, cw*ch)
		}
		// The eighths grow by whole rows, from the bottom.
		prev := 0
		for i := 0; i < 8; i++ {
			n := count(all(rune(0x2581 + i)))
			if n < prev || n%cw != 0 {
				t.Errorf("%dx%d: eighth %d covers %d pixels after %d", cw, ch, i+1, n, prev)
			}
			prev = n
		}
	}
}

// TestLinesMeetAtTheEdges checks that a line that leaves a cell is the same,
// pixel for pixel, as the line of the next cell that arrives, and that a side
// with no arm is empty.
func TestLinesMeetAtTheEdges(t *testing.T) {
	// Arms are up, down, left, right.
	type chars struct {
		straightH, straightV rune
		list                 map[rune][4]bool
	}
	families := []chars{
		{0x2500, 0x2502, map[rune][4]bool{
			0x250c: {false, true, false, true}, 0x2510: {false, true, true, false},
			0x2514: {true, false, false, true}, 0x2518: {true, false, true, false},
			0x251c: {true, true, false, true}, 0x2524: {true, true, true, false},
			0x252c: {false, true, true, true}, 0x2534: {true, false, true, true},
			0x253c: {true, true, true, true}, 0x2574: {false, false, true, false},
			0x2575: {true, false, false, false}, 0x2576: {false, false, false, true},
			0x2577: {false, true, false, false},
		}},
		{0x2550, 0x2551, map[rune][4]bool{
			0x2554: {false, true, false, true}, 0x2557: {false, true, true, false},
			0x255a: {true, false, false, true}, 0x255d: {true, false, true, false},
			0x256c: {true, true, true, true},
		}},
	}
	for _, size := range cellSizes {
		cw, ch := size[0], size[1]
		for _, fam := range families {
			h := coverage(shapes[fam.straightH], cw, ch)
			v := coverage(shapes[fam.straightV], cw, ch)
			// What a line looks like where it crosses each side of the cell.
			want := [4][]bool{edge(v, 0), edge(v, 1), edge(h, 2), edge(h, 3)}
			for r, arms := range fam.list {
				px := coverage(shapes[r], cw, ch)
				for side := 0; side < 4; side++ {
					got := edge(px, side)
					if !arms[side] {
						want := make([]bool, len(got))
						if !slices.Equal(got, want) {
							t.Errorf("%dx%d: %U paints on side %d, which has no arm", cw, ch, r, side)
						}
						continue
					}
					if !slices.Equal(got, want[side]) {
						t.Errorf("%dx%d: the arm of %U on side %d does not meet the line", cw, ch, r, side)
					}
				}
			}
			// A straight line meets itself: its two ends are the same.
			if !slices.Equal(edge(h, 2), edge(h, 3)) || !slices.Equal(edge(v, 0), edge(v, 1)) {
				t.Errorf("%dx%d: %U or %U does not meet itself", cw, ch, fam.straightH, fam.straightV)
			}
		}
	}
}

func TestShadesMixTheColours(t *testing.T) {
	for _, tc := range []struct {
		r    rune
		want float64
	}{{0x2591, .25}, {0x2592, .5}, {0x2593, .75}} {
		if sh := shapes[tc.r]; sh.Alpha != tc.want {
			t.Errorf("%U has alpha %v, want %v", tc.r, sh.Alpha, tc.want)
		}
	}
	// Math.round(0 + 255 * 0.25) is 64, and halves go up.
	if got := shade(0, 255, .25); got != 64 {
		t.Errorf("shade(0, 255, .25) = %d, want 64", got)
	}
	if got := shade(10, 11, .5); got != 11 {
		t.Errorf("shade(10, 11, .5) = %d, want 11 (10.5 rounds up)", got)
	}
	if got := shade(11, 10, .5); got != 11 {
		t.Errorf("shade(11, 10, .5) = %d, want 11 (10.5 rounds up)", got)
	}
}

func TestDrawnIsSortedAndHasTheTriangle(t *testing.T) {
	d := Drawn()
	if !slices.IsSorted(d) {
		t.Error("Drawn is not sorted")
	}
	if !slices.Contains(d, RightTriangle) {
		t.Error("Drawn does not hold the triangle")
	}
	if _, ok := ShapeFor(RightTriangle); ok {
		t.Error("the triangle is not a table shape: the table is the one of the web player")
	}
	if len(d) != len(shapes)+1 {
		t.Errorf("%d drawn symbols for %d shapes", len(d), len(shapes))
	}
}

// TestTableMatchesTheWebPlayer reads the code points of web/painter.js and
// compares them with the table, so that the two cannot drift apart.
func TestTableMatchesTheWebPlayer(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "web", "painter.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(data)
	var want []rune
	add := func(s string) {
		v, err := strconv.ParseInt(s, 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, rune(v))
	}
	// shape(0x2580, ...) and shape(0x2590, ...)
	for _, m := range regexp.MustCompile(`(?m)^shape\(0x([0-9a-fA-F]+),`).FindAllStringSubmatch(js, -1) {
		add(m[1])
	}
	// for (let i = 1; i <= 8; i++) shape(0x2580 + i, ...)
	loops := regexp.MustCompile(`for \(let i = 1; i <= (\d+); i\+\+\) shape\(0x([0-9a-fA-F]+) \+ i,`).FindAllStringSubmatch(js, -1)
	if len(loops) != 2 {
		t.Fatalf("found %d loops of shapes in web/painter.js, expected 2: the table changed its form, so read it again here", len(loops))
	}
	for _, m := range loops {
		n, _ := strconv.Atoi(m[1])
		base, _ := strconv.ParseInt(m[2], 16, 32)
		for i := 1; i <= n; i++ {
			want = append(want, rune(base)+rune(i))
		}
	}
	// 0x2500: [0, 0, 1, 1], // ─
	box := regexp.MustCompile(`(?m)^\s+0x([0-9a-fA-F]+): \[[0-9, ]+\],`).FindAllStringSubmatch(js, -1)
	if len(box) == 0 {
		t.Fatal("found no box characters in web/painter.js")
	}
	for _, m := range box {
		add(m[1])
	}
	slices.Sort(want)

	var got []rune
	for r := range shapes {
		got = append(got, r)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the table has %d characters, the web player %d\nhere:   %U\nthere:  %U", len(got), len(want), got, want)
	}
}
