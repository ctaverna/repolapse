package cell

import (
	"strings"
	"testing"
)

var (
	white = RGB{255, 255, 255}
	red   = RGB{200, 0, 0}
	navy  = RGB{0, 0, 80}
)

func line(g *Grid, y int) string { return g.Lines()[y] }

func TestNewGrid(t *testing.T) {
	g := NewGrid(4, 2)
	if g.W != 4 || g.H != 2 || len(g.Cells) != 8 {
		t.Fatalf("grid is %dx%d with %d cells", g.W, g.H, len(g.Cells))
	}
	if c := g.At(3, 1); c.Rune != ' ' || c.FG != white || c.BG != (RGB{}) {
		t.Errorf("a new cell is %+v", *c)
	}
	// Silly sizes do not panic.
	for _, s := range [][2]int{{0, 0}, {-3, 5}, {5, -1}} {
		if g := NewGrid(s[0], s[1]); len(g.Cells) != 0 {
			t.Errorf("NewGrid(%d, %d) has %d cells", s[0], s[1], len(g.Cells))
		}
	}
}

func TestAtOutside(t *testing.T) {
	g := NewGrid(3, 3)
	for _, p := range [][2]int{{-1, 0}, {0, -1}, {3, 0}, {0, 3}} {
		if g.At(p[0], p[1]) != nil {
			t.Errorf("At(%d, %d) should be nil", p[0], p[1])
		}
	}
}

func TestPutAndKeepBackground(t *testing.T) {
	g := NewGrid(3, 1)
	g.Put(1, 0, 'x', red, &navy)
	g.Put(1, 0, 'y', white, nil) // nil keeps the background
	c := g.At(1, 0)
	if c.Rune != 'y' || c.FG != white || c.BG != navy {
		t.Errorf("cell = %+v, want y, white on navy", *c)
	}
}

func TestPutOutsideIsIgnored(t *testing.T) {
	g := NewGrid(3, 2)
	before := g.Hash()
	for _, p := range [][2]int{{-1, 0}, {3, 0}, {0, -1}, {0, 2}, {100, 100}, {-100, -100}} {
		g.Put(p[0], p[1], 'x', red, &navy)
	}
	// Text that starts left of the grid may reach in; text that is wholly
	// outside may not.
	for _, p := range [][2]int{{3, 0}, {0, -1}, {0, 2}, {100, 100}, {-100, -100}} {
		g.Text(p[0], p[1], "abc", red, &navy)
	}
	g.Fill(-5, -5, 2, 2, navy)
	g.Fill(10, 10, 2, 2, navy)
	if g.Hash() != before {
		t.Errorf("writing outside changed the grid")
	}
}

func TestClippingRow(t *testing.T) {
	g := NewGrid(5, 4)
	g.Top = 2
	g.Fill(0, 0, 5, 2, navy)
	g.Fill(0, 1, 5, 2, navy) // only row 2 is below the clip
	g.Put(0, 0, 'a', red, nil)
	g.Put(0, 1, 'b', red, nil)
	g.Put(0, 2, 'c', red, nil)
	g.Text(0, 1, "zzzzz", red, nil)
	if got := line(g, 0) + line(g, 1); strings.TrimSpace(got) != "" {
		t.Errorf("rows above the clip changed: %q", got)
	}
	if g.At(0, 2).Rune != 'c' {
		t.Errorf("row 2 should be drawn")
	}
	if g.At(0, 1).BG != (RGB{}) || g.At(0, 2).BG != navy {
		t.Errorf("fill should clip at Top")
	}
	// A clipping row below zero is the same as none.
	g.Top = -3
	g.Put(0, 0, 'q', red, nil)
	if g.At(0, 0).Rune != 'q' {
		t.Errorf("a negative Top should not clip")
	}
}

func TestTextAdvances(t *testing.T) {
	g := NewGrid(10, 1)
	x := g.Text(1, 0, "ab", red, nil)
	x = g.Text(x, 0, "cd", white, nil)
	if x != 5 {
		t.Errorf("x = %d, want 5", x)
	}
	if got := line(g, 0); got != " abcd     " {
		t.Errorf("row = %q", got)
	}
	// The returned column counts text above the clip, so that layouts do not move.
	g.Top = 1
	g.H = 1
	if x := g.Text(2, 0, "abc", red, nil); x != 5 {
		t.Errorf("clipped text returned %d, want 5", x)
	}
}

func TestTextStopsAtTheEdge(t *testing.T) {
	g := NewGrid(4, 1)
	x := g.Text(2, 0, "abcdef", red, nil)
	if got := line(g, 0); got != "  ab" {
		t.Errorf("row = %q", got)
	}
	if x != 4 {
		t.Errorf("x = %d, want 4 (where it stopped)", x)
	}
}

func TestTextLeftOfTheGridCountsButIsSkipped(t *testing.T) {
	g := NewGrid(5, 1)
	x := g.Text(-2, 0, "abcd", red, nil)
	if got := line(g, 0); got != "cd   " {
		t.Errorf("row = %q, want the part inside", got)
	}
	if x != 2 {
		t.Errorf("x = %d, want 2", x)
	}
}

func TestWideRunes(t *testing.T) {
	g := NewGrid(6, 1)
	x := g.Text(0, 0, "a世b", red, nil)
	if x != 4 {
		t.Errorf("x = %d, want 4: a (1) + 世 (2) + b (1)", x)
	}
	if got := line(g, 0); got != "a世b  " {
		t.Errorf("row = %q (the second half of a wide rune is left out)", got)
	}
	if g.At(2, 0).Rune != 0 {
		t.Errorf("the second half should hold rune 0, got %q", g.At(2, 0).Rune)
	}
}

func TestWideRuneThatDoesNotFitIsNotHalfDrawn(t *testing.T) {
	g := NewGrid(3, 1)
	g.Text(2, 0, "世", red, nil)
	if got := line(g, 0); got != "   " {
		t.Errorf("row = %q, want nothing drawn", got)
	}
	g.Put(2, 0, '世', red, nil)
	if got := line(g, 0); got != "   " {
		t.Errorf("Put: row = %q, want nothing drawn", got)
	}
	// Text after a wide rune that does not fit is not drawn either.
	g2 := NewGrid(3, 1)
	g2.Text(1, 0, "a世b", red, nil)
	if got := line(g2, 0); got != " a " {
		t.Errorf("row = %q, want only the a", got)
	}
}

func TestCombiningMarksTakeNoCells(t *testing.T) {
	g := NewGrid(4, 1)
	x := g.Text(0, 0, "e\u0301x", red, nil)
	if x != 2 {
		t.Errorf("x = %d, want 2", x)
	}
	if got := line(g, 0); got != "ex  " {
		t.Errorf("row = %q", got)
	}
	g.Put(3, 0, '\u0301', red, nil)
	if got := line(g, 0); got != "ex  " {
		t.Errorf("Put of a combining mark changed the row: %q", got)
	}
}

func TestOverwritingHalfOfAWideRuneClearsTheOtherHalf(t *testing.T) {
	for _, pos := range []int{1, 2} {
		g := NewGrid(5, 1)
		g.Text(1, 0, "世", red, nil)
		g.Put(pos, 0, 'x', white, nil)
		got := line(g, 0)
		want := map[int]string{1: "  x  ", 2: "   x  "}[pos]
		_ = want
		if strings.ContainsRune(got, '世') {
			t.Errorf("writing at %d left the wide rune in %q", pos, got)
		}
		for i := range g.Cells {
			if g.Cells[i].Rune == 0 {
				t.Errorf("writing at %d left a stray second half at %d", pos, i)
			}
		}
	}
}

func TestRedrawingAWideRuneInPlace(t *testing.T) {
	g := NewGrid(4, 1)
	g.Text(0, 0, "世", red, nil)
	g.Text(0, 0, "世", white, nil)
	if got := line(g, 0); got != "世  " {
		t.Errorf("row = %q", got)
	}
	if g.At(0, 0).FG != white || g.At(1, 0).Rune != 0 {
		t.Errorf("cells = %+v %+v", *g.At(0, 0), *g.At(1, 0))
	}
}

func TestFill(t *testing.T) {
	g := NewGrid(5, 3)
	g.Text(0, 1, "hello", red, nil)
	g.Fill(1, 0, 3, 2, navy)
	if g.At(2, 1).Rune != ' ' || g.At(2, 1).BG != navy {
		t.Errorf("filled cell = %+v", *g.At(2, 1))
	}
	if g.At(2, 1).FG != red {
		t.Errorf("fill should keep the foreground")
	}
	if g.At(0, 1).Rune != 'h' || g.At(4, 1).Rune != 'o' || g.At(2, 2).BG != (RGB{}) {
		t.Errorf("fill spilled outside its rectangle")
	}
	g.Fill(3, 2, 99, 99, navy) // runs off the edge
	if g.At(4, 2).BG != navy {
		t.Errorf("fill should be cut at the edge, not skipped")
	}
}

func TestWidth(t *testing.T) {
	cases := map[rune]int{
		'a': 1, '█': 1, '▄': 1, '■': 1, '·': 1, '─': 1, '╌': 1, '▲': 1, // the skyline's own characters
		'世': 2, 'ア': 2, '\u0301': 0, '\u200b': 0, '\x00': 0, '\n': 0,
	}
	for r, want := range cases {
		if got := Width(r); got != want {
			t.Errorf("Width(%q) = %d, want %d", r, got, want)
		}
	}
	if got := StringWidth("a世b\u0301"); got != 4 {
		t.Errorf("StringWidth = %d, want 4", got)
	}
}

func TestLerp(t *testing.T) {
	a, b := RGB{0, 100, 200}, RGB{100, 200, 0}
	cases := []struct {
		t    float64
		want RGB
	}{
		{0, a}, {1, b}, {0.5, RGB{50, 150, 100}}, {0.25, RGB{25, 125, 150}},
		{2, RGB{200, 255, 0}}, // extrapolates, kept in range
		{-1, RGB{0, 0, 255}},  // likewise
	}
	for _, c := range cases {
		if got := Lerp(a, b, c.t); got != c.want {
			t.Errorf("Lerp(%v) = %+v, want %+v", c.t, got, c.want)
		}
	}
}

func TestScale(t *testing.T) {
	c := RGB{100, 200, 50}
	cases := []struct {
		k    float64
		want RGB
	}{
		{1, c}, {0.5, RGB{50, 100, 25}}, {2, RGB{200, 255, 100}}, {0, RGB{}}, {-1, RGB{}},
	}
	for _, tc := range cases {
		if got := Scale(c, tc.k); got != tc.want {
			t.Errorf("Scale(%v) = %+v, want %+v", tc.k, got, tc.want)
		}
	}
}

func TestHashSeesRunesAndColours(t *testing.T) {
	a, b := NewGrid(3, 2), NewGrid(3, 2)
	if a.Hash() != b.Hash() {
		t.Fatalf("equal grids have different hashes")
	}
	b.Put(1, 1, 'x', white, nil)
	if a.Hash() == b.Hash() {
		t.Errorf("a different rune gives the same hash")
	}
	c := NewGrid(3, 2)
	c.Put(1, 1, ' ', white, &navy)
	if a.Hash() == c.Hash() {
		t.Errorf("a different background gives the same hash")
	}
	d := NewGrid(3, 2)
	d.Put(1, 1, ' ', red, nil)
	if a.Hash() == d.Hash() {
		t.Errorf("a different foreground gives the same hash")
	}
}

func TestLines(t *testing.T) {
	g := NewGrid(3, 2)
	g.Text(0, 0, "ab", red, nil)
	g.Text(1, 1, "世", red, nil)
	lines := g.Lines()
	if len(lines) != 2 || lines[0] != "ab " || lines[1] != " 世" {
		t.Errorf("lines = %q", lines)
	}
}
