package territory

import (
	"fmt"
	"math"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

func TestHighlightColor(t *testing.T) {
	h := build(
		commit{author: "Ada", date: date(0), adds: []string{"a/x.go"}},
		commit{author: "Bob", date: date(1), adds: []string{"a/y.go"}},
		commit{author: "Cy", date: date(2), adds: []string{"a/z.go"}},
	)
	for _, shape := range []Shape{Blocks, Colony} {
		m := newMap(h, shape)
		own := map[string]cell.RGB{}
		for _, a := range []string{"Ada", "Bob", "Cy"} {
			own[a] = m.Color(a)
		}
		m.SetHighlight("Cy")
		for a, col := range own {
			want := skyline.Grey(col)
			if a == "Cy" {
				want = col
			}
			if got := m.Color(a); got != want {
				t.Errorf("shape %v, %s: colour %v, want %v", shape, a, got, want)
			}
		}
		m.SetHighlight("")
		for a, col := range own {
			if got := m.Color(a); got != col {
				t.Errorf("shape %v, %s after the highlight is off: colour %v, want %v", shape, a, got, col)
			}
		}
	}
}

// Authors whose names differ only by case are all highlighted when the name
// is given in any spelling, each in the colour they have without it.
func TestHighlightTwoSpellings(t *testing.T) {
	h := build(
		commit{author: "Victor Felder", date: date(0), adds: []string{"a/x.go"}},
		commit{author: "Victor Felder", date: date(1), adds: []string{"a/y.go"}},
		commit{author: "victor felder", date: date(2), adds: []string{"a/z.go"}},
		commit{author: "Bob", date: date(3), adds: []string{"a/w.go"}},
		commit{author: "Bob", date: date(4), adds: []string{"a/v.go"}},
		commit{author: "Bob", date: date(5), adds: []string{"a/u.go"}},
	)
	for _, shape := range []Shape{Blocks, Colony} {
		m := newMap(h, shape)
		own := map[string]cell.RGB{}
		for _, a := range []string{"Victor Felder", "victor felder", "Bob"} {
			own[a] = m.Color(a)
		}
		if own["Victor Felder"] == own["victor felder"] {
			t.Fatal("the two spellings have the same colour: the test cannot tell them apart")
		}
		m.SetHighlight("Victor Felder", "victor felder")
		for a, col := range own {
			want := col
			if a == "Bob" {
				want = skyline.Grey(col)
			}
			if got := m.Color(a); got != want {
				t.Errorf("shape %v, %s: colour %v, want %v", shape, a, got, want)
			}
		}
	}
}

func relLum(c cell.RGB) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func contrast(a, b cell.RGB) float64 {
	la, lb := relLum(a), relLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// The name of an author in grey on the ticker row of the map reads against it.
func TestGreyContrastOnTicker(t *testing.T) {
	h := build(commit{author: "Ada", date: date(0), adds: []string{"a/x.go"}})
	m := newMap(h, Blocks)
	m.Update(1)
	cols := []cell.RGB{skyline.UnknownAuthor()}
	for _, c := range skyline.AuthorColors(manyAuthors(40)) {
		cols = append(cols, c)
	}
	for _, c := range cols {
		m.base[0] = c
		m.SetHighlight("Nobody")
		g := cell.NewGrid(60, 4)
		m.drawTicker(g)
		var name *cell.Cell
		for x := 0; x < g.W; x++ {
			if cl := g.At(x, g.H-1); cl.Rune == 'A' {
				name = cl
				break
			}
		}
		if name == nil {
			t.Fatal("the author is not on the ticker")
		}
		if got := contrast(name.FG, name.BG); got < 4.5 {
			t.Errorf("grey of %v is %v, contrast %.2f < 4.5", c, name.FG, got)
		}
	}
}

func manyAuthors(n int) []history.Commit {
	var cs []history.Commit
	for i := 0; i < n; i++ {
		cs = append(cs, history.Commit{Author: fmt.Sprintf("author %d", i)})
	}
	return cs
}

// With a highlight, a tile of an author in grey flashes only a little toward
// white when its file is added or changed; the flash of the highlighted
// author, the red of a deletion and everything without a highlight are as
// they were.
func TestHighlightFlash(t *testing.T) {
	h := build(
		commit{author: "Ada", date: date(0), adds: []string{"a/x.go", "a/y.go", "a/d.go"}},
		commit{author: "Bob", date: date(1), adds: []string{"a/z.go"}, mods: []string{"a/y.go"}},
		commit{author: "Bob", date: date(2), dels: []string{"a/d.go"}},
	)
	flashOf := func(m *Map, path string) cell.RGB {
		for _, g := range m.groups {
			for _, tl := range g.tiles {
				if tl.path == path {
					return m.tileColor(tl, max(tl.frame, tl.dead))
				}
			}
		}
		t.Fatalf("no tile for %s", path)
		return cell.RGB{}
	}
	for _, shape := range []Shape{Blocks, Colony} {
		plain := newMap(h, shape)
		plain.Update(3)
		hi := newMap(h, shape)
		hi.SetHighlight("Ada")
		hi.Update(3)
		// Every tile that is not Bob's, or not a flash, is as without the highlight
		// apart from the grey colour: check the cases one by one.
		white := cell.RGB{R: 255, G: 255, B: 255}

		for _, p := range []string{"a/z.go", "a/y.go"} { // Bob adds, Bob changes
			got, base := flashOf(hi, p), hi.Color("Bob")
			limit := cell.Lerp(base, white, skyline.GreyFlash)
			if got.R > limit.R || got.G > limit.G || got.B > limit.B {
				t.Errorf("shape %v, %s: flash %v is above %v", shape, p, got, limit)
			}
			if got.R > 200 {
				t.Errorf("shape %v, %s: flash %v is near white", shape, p, got)
			}
			if flashOf(plain, p).R < 200 {
				t.Errorf("shape %v, %s: the flash without a highlight changed: %v", shape, p, flashOf(plain, p))
			}
		}
		// The red of a deletion is the same.
		if a, b := flashOf(hi, "a/d.go"), flashOf(plain, "a/d.go"); a != b {
			t.Errorf("shape %v: deleted tile %v with the highlight, %v without", shape, a, b)
		}
		// The highlighted author's flash is the same as without.
		hi2, plain2 := newMap(h, shape), newMap(h, shape)
		hi2.SetHighlight("Ada")
		hi2.Update(1)
		plain2.Update(1)
		for _, p := range []string{"a/x.go", "a/y.go"} {
			if a, b := flashOf(hi2, p), flashOf(plain2, p); a != b {
				t.Errorf("shape %v, %s: flash %v with the highlight, %v without", shape, p, a, b)
			}
		}
	}
}
