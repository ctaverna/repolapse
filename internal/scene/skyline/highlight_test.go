package skyline

import (
	"math"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
)

// linear is a channel of sRGB in linear light, as WCAG defines it.
func linear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relLum(c cell.RGB) float64 {
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// contrast is the WCAG contrast ratio of two colours.
func contrast(a, b cell.RGB) float64 {
	la, lb := relLum(a), relLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// minContrast is the WCAG contrast of normal text at level AA.
const minContrast = 4.5

// greyInputs are the colours an author may have: the palette, the colour of
// an unknown author and the hues of the authors past the palette.
func greyInputs() []cell.RGB {
	in := append([]cell.RGB{unknownAuthor}, palette...)
	for h := 0.0; h < 1; h += 0.01 {
		in = append(in, hsv(h, 0.5, 0.97))
	}
	return in
}

// A name in grey, drawn on the board as DrawBoard draws it, reads against the
// panel, for every colour an author can have; so does the name on the ticker.
func TestGreyContrast(t *testing.T) {
	for _, c := range greyInputs() {
		grey := Grey(c)
		g := cell.NewGrid(30, 5)
		DrawBoard(g, 0, 0, 3, 30, "TOP", []Author{{Name: "Ada", Commits: 3}}, func(string) cell.RGB { return grey }, "", 0)
		name := g.At(4, 1)
		if name.Rune != 'A' {
			t.Fatalf("the name is not where the test looks: %q", name.Rune)
		}
		if got := contrast(name.FG, name.BG); got < minContrast {
			t.Errorf("board: grey of %v is %v, contrast %.2f < %.1f", c, grey, got, minContrast)
		}
		if got := contrast(grey, tickerBG); got < minContrast {
			t.Errorf("ticker: grey of %v is %v, contrast %.2f < %.1f", c, grey, got, minContrast)
		}
	}
}

// The grey keeps the order of brightness of the colours it comes from, where
// the minimum does not flatten it.
func TestGreyFollowsLuma(t *testing.T) {
	dark, bright := Grey(cell.RGB{R: 255, G: 255, B: 255}), Grey(cell.RGB{})
	if dark.R <= bright.R {
		t.Errorf("white gives %v, black gives %v", dark, bright)
	}
	if want := uint8(greyMin); bright.R != want {
		t.Errorf("black gives %v, want the minimum %d", bright, want)
	}
}

func TestGrey(t *testing.T) {
	for _, c := range palette {
		g := Grey(c)
		if g.R != g.G || g.G != g.B {
			t.Errorf("Grey(%v) = %v is not grey", c, g)
		}
		if lum := max(c.R, c.G, c.B); g.R > lum && g.R > greyMin {
			t.Errorf("Grey(%v) = %v is lighter than the colour", c, g)
		}
	}
}

func TestHighlightColor(t *testing.T) {
	h := &history.History{}
	for _, a := range []string{"Ada", "Ada", "Bob", "Cy"} {
		h.Commits = append(h.Commits, history.Commit{Author: a, Changes: add("a.go")})
	}
	c := newCity(h, 4)
	own := map[string]cell.RGB{}
	for _, a := range []string{"Ada", "Bob", "Cy", "Nobody"} {
		own[a] = c.Color(a)
	}
	c.SetHighlight("Bob")
	for a, col := range own {
		want := Grey(col)
		if a == "Bob" {
			want = col
		}
		if got := c.Color(a); got != want {
			t.Errorf("%s: colour %v, want %v", a, got, want)
		}
	}
	c.SetHighlight("")
	for a, col := range own {
		if got := c.Color(a); got != col {
			t.Errorf("%s after the highlight is off: colour %v, want %v", a, got, col)
		}
	}
}

// Authors whose names differ only by case are all highlighted when the name
// is given in any spelling, each in the colour they have without it.
func TestHighlightTwoSpellings(t *testing.T) {
	h := &history.History{}
	for _, a := range []string{"Victor Felder", "Victor Felder", "victor felder", "Bob", "Bob", "Bob"} {
		h.Commits = append(h.Commits, history.Commit{Author: a, Changes: add("a.go")})
	}
	c := newCity(h, 6)
	own := map[string]cell.RGB{}
	for _, a := range []string{"Victor Felder", "victor felder", "Bob"} {
		own[a] = c.Color(a)
	}
	if own["Victor Felder"] == own["victor felder"] {
		t.Fatal("the two spellings have the same colour: the test cannot tell them apart")
	}
	c.SetHighlight("Victor Felder", "victor felder")
	for a, col := range own {
		want := col
		if a == "Bob" {
			want = Grey(col)
		}
		if got := c.Color(a); got != want {
			t.Errorf("%s: colour %v, want %v", a, got, want)
		}
	}
}

// litColor draws one window of the given kind and author at its first frame and
// gives the colour it has.
func litColor(c *City, w Window) cell.RGB {
	g := cell.NewGrid(8, 8)
	b := &Building{Lit: map[uint32]Window{1: w}}
	c.drawLit(g, b, 0, 7, 6, []int{0, 1, 2, 3}, '▪', cell.RGB{R: 20, G: 20, B: 30}, w.Frame)
	for i := range g.Cells {
		if g.Cells[i].Rune == '█' {
			return g.Cells[i].FG
		}
	}
	return cell.RGB{}
}

// With a highlight, the window of a new file of an author in grey flashes only
// a little toward white; the highlighted author's flash is the same as ever.
func TestHighlightFlashOfNewFile(t *testing.T) {
	h := &history.History{}
	h.Commits = append(h.Commits,
		history.Commit{Author: "Ada", Changes: add("a.go")},
		history.Commit{Author: "Bob", Changes: add("b.go")})
	c := newCity(h, 2)
	white := cell.RGB{R: 255, G: 255, B: 255}
	ada, bob := c.Color("Ada"), c.Color("Bob")

	apply := func(highlight string) map[string]Window {
		c := newCity(h, 2)
		c.SetHighlight(highlight)
		c.applyUntil(2, 5)
		out := map[string]Window{}
		for _, b := range c.buildings {
			for _, w := range b.Lit {
				if w.Color == ada || w.Color == Grey(ada) {
					out["Ada"] = w
				} else {
					out["Bob"] = w
				}
			}
		}
		return out
	}

	// No highlight: everything is as it was.
	for a, w := range apply("") {
		if w.Grey {
			t.Errorf("%s: window marked grey without a highlight", a)
		}
		if got := litColor(c, w); got != white {
			t.Errorf("%s, no highlight: flash %v, want white", a, got)
		}
	}
	// Highlight on Ada: hers is white, Bob's stays near his grey.
	ws := apply("Ada")
	if w := ws["Ada"]; w.Grey || litColor(c, w) != white || w.Color != ada {
		t.Errorf("highlighted author: window %+v, flash %v", w, litColor(c, w))
	}
	w := ws["Bob"]
	if !w.Grey || w.Color != Grey(bob) {
		t.Fatalf("author in grey: window %+v", w)
	}
	got := litColor(c, w)
	limit := cell.Lerp(w.Color, white, GreyFlash)
	if got != limit {
		t.Errorf("author in grey: flash %v, want %v", got, limit)
	}
	if got.R > 200 {
		t.Errorf("author in grey: flash %v is near white", got)
	}
	// A deletion is not touched by the highlight.
	del := Window{Frame: 5, Color: Grey(bob), Kind: FileDeleted, Grey: true}
	g := cell.NewGrid(8, 8)
	b := &Building{Lit: map[uint32]Window{1: del}}
	c.drawLit(g, b, 0, 7, 6, []int{0, 1, 2, 3}, '▪', cell.RGB{}, 5)
	found := false
	for i := range g.Cells {
		if g.Cells[i].Rune == 'x' && g.Cells[i].FG == deleteFlag {
			found = true
		}
	}
	if !found {
		t.Error("the red of a deletion changed")
	}
}
