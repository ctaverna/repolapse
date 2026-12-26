package raster

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
)

var (
	white = cell.RGB{R: 255, G: 255, B: 255}
	navy  = cell.RGB{R: 10, G: 20, B: 80}
	red   = cell.RGB{R: 220, G: 30, B: 30}
)

func newTestPainter(t testing.TB, w, h int) *Painter {
	t.Helper()
	l, err := NewLayout(w, h)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPainter(l)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// blankGrid is a grid of spaces on a background.
func blankGrid(l Layout, bg cell.RGB) *cell.Grid {
	g := cell.NewGrid(l.Cols, l.Rows)
	for i := range g.Cells {
		g.Cells[i].BG = bg
	}
	return g
}

func pixelAt(img *image.RGBA, x, y int) cell.RGB {
	c := img.RGBAAt(x, y)
	return cell.RGB{R: c.R, G: c.G, B: c.B}
}

func TestPictureHasTheSizeAskedAndBlackMargins(t *testing.T) {
	p := newTestPainter(t, 1001, 777)
	l := p.Layout()
	if got := p.Image().Rect; got != image.Rect(0, 0, 1001, 777) {
		t.Fatalf("picture is %v", got)
	}
	if _, err := p.Paint(blankGrid(l, navy)); err != nil {
		t.Fatal(err)
	}
	img := p.Image()
	if c := img.RGBAAt(0, 0); l.MarginX > 0 && c != (color.RGBA{A: 255}) {
		t.Errorf("margin is %v, want opaque black", c)
	}
	if c := img.RGBAAt(1000, 776); c != (color.RGBA{A: 255}) {
		t.Errorf("last pixel is %v, want opaque black", c)
	}
	if got := pixelAt(img, l.MarginX, l.MarginY); got != navy {
		t.Errorf("first cell is %v, want the background", got)
	}
	last := pixelAt(img, l.MarginX+l.Cols*l.CellW-1, l.MarginY+l.Rows*l.CellH-1)
	if last != navy {
		t.Errorf("last cell is %v, want the background", last)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 255 {
			t.Fatalf("pixel %d is not opaque", i/4)
		}
	}
}

func TestPaintRefusesAGridOfAnotherSize(t *testing.T) {
	p := newTestPainter(t, 800, 448)
	if _, err := p.Paint(cell.NewGrid(99, 28)); err == nil {
		t.Error("a grid of 99x28 was painted in 100x28")
	}
	if _, err := p.Paint(nil); err == nil {
		t.Error("a nil grid was painted")
	}
}

func TestBlockCharactersFillTheirCell(t *testing.T) {
	p := newTestPainter(t, 800, 448)
	l := p.Layout()
	g := blankGrid(l, navy)
	g.Put(3, 4, '█', red, nil)
	g.Put(4, 4, '▄', red, nil)
	g.Put(5, 4, '▒', red, nil)
	if _, err := p.Paint(g); err != nil {
		t.Fatal(err)
	}
	img := p.Image()
	at := func(cx, cy, dx, dy int) cell.RGB {
		return pixelAt(img, l.MarginX+cx*l.CellW+dx, l.MarginY+cy*l.CellH+dy)
	}
	for dy := 0; dy < l.CellH; dy++ {
		for dx := 0; dx < l.CellW; dx++ {
			if got := at(3, 4, dx, dy); got != red {
				t.Fatalf("full block at %d,%d is %v", dx, dy, got)
			}
			want := navy
			if dy >= l.CellH/2 {
				want = red
			}
			if got := at(4, 4, dx, dy); got != want {
				t.Fatalf("lower half at %d,%d is %v, want %v", dx, dy, got, want)
			}
			// The shade is half way between the colours.
			mixed := cell.RGB{R: shade(navy.R, red.R, .5), G: shade(navy.G, red.G, .5), B: shade(navy.B, red.B, .5)}
			if got := at(5, 4, dx, dy); got != mixed {
				t.Fatalf("shade at %d,%d is %v, want %v", dx, dy, got, mixed)
			}
		}
	}
	if got := at(6, 4, 0, 0); got != navy {
		t.Errorf("next cell is %v", got)
	}
}

// outsideIs checks that the two pictures are the same outside a rectangle.
func outsideIs(t *testing.T, a, b *image.RGBA, inside image.Rectangle) bool {
	t.Helper()
	for y := 0; y < a.Rect.Dy(); y++ {
		for x := 0; x < a.Rect.Dx(); x++ {
			if (image.Point{X: x, Y: y}).In(inside) {
				continue
			}
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				t.Errorf("pixel %d,%d differs, outside %v", x, y, inside)
				return false
			}
		}
	}
	return true
}

func cellRect(l Layout, x, y, span int) image.Rectangle {
	x0, y0 := l.MarginX+x*l.CellW, l.MarginY+y*l.CellH
	return image.Rect(x0, y0, x0+span*l.CellW, y0+l.CellH)
}

// TestNothingIsDrawnOutsideTheCells draws every character of ASCII, some of
// the Latin range, wide characters, and characters no font has, alone on a
// grid, and compares with the same grid with a space there.
func TestNothingIsDrawnOutsideTheCells(t *testing.T) {
	runes := []rune{'W', 'M', '@', 'g', 'j', 'Q', '|', '_', '~', '[', 'É', 'ñ', 'ǅ', '─', '▶', '■', '…', '→',
		'漢', '字', '한', '😀', '\u0627', '\U0010ffff', '\ufffd', 0xd800, 0x7fffffff, -3, '\u00a0'}
	for r := ' '; r < 0x7f; r++ {
		runes = append(runes, r)
	}
	for _, size := range [][2]int{{800, 448}, {1920, 1080}, {1100, 1000}} {
		p := newTestPainter(t, size[0], size[1])
		q := newTestPainter(t, size[0], size[1])
		l := p.Layout()
		for _, r := range runes {
			span := 1
			if cell.Width(r) == 2 {
				span = 2
			}
			base := blankGrid(l, navy)
			g := blankGrid(l, navy)
			x, y := 5, 7
			g.Cells[y*g.W+x] = cell.Cell{Rune: r, FG: white, BG: navy}
			if span == 2 {
				g.Cells[y*g.W+x+1] = cell.Cell{Rune: 0, FG: white, BG: navy}
			}
			if _, err := p.Paint(base); err != nil {
				t.Fatal(err)
			}
			if _, err := q.Paint(g); err != nil {
				t.Fatal(err)
			}
			if !outsideIs(t, p.Image(), q.Image(), cellRect(l, x, y, span)) {
				t.Fatalf("%dx%d: %U is drawn outside its %d cells", size[0], size[1], r, span)
			}
		}
	}
}

func TestACharacterIsCentredInItsCells(t *testing.T) {
	p := newTestPainter(t, 1920, 1080)
	l := p.Layout()
	for _, tc := range []struct {
		r    rune
		span int
	}{{'H', 1}, {'I', 1}, {'漢', 2}, {'▶', 1}} {
		g := blankGrid(l, cell.RGB{})
		g.Cells[5*g.W+5] = cell.Cell{Rune: tc.r, FG: white}
		if tc.span == 2 {
			g.Cells[5*g.W+6] = cell.Cell{FG: white}
		}
		p = newTestPainter(t, 1920, 1080)
		if _, err := p.Paint(g); err != nil {
			t.Fatal(err)
		}
		box := image.Rectangle{}
		r := cellRect(l, 5, 5, tc.span)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if pixelAt(p.Image(), x, y) != (cell.RGB{}) {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if box.Empty() {
			t.Errorf("%U draws nothing", tc.r)
			continue
		}
		left, right := box.Min.X-r.Min.X, r.Max.X-box.Max.X
		if d := left - right; d < -2 || d > 2 {
			t.Errorf("%U: %d pixels free at the left and %d at the right", tc.r, left, right)
		}
	}
}

func TestACharacterNoFontHasIsAnEmptyBox(t *testing.T) {
	p := newTestPainter(t, 800, 448)
	l := p.Layout()
	g := blankGrid(l, cell.RGB{})
	g.Put(2, 2, '漢', white, nil)
	g.Put(6, 2, '字', white, nil)
	g.Put(10, 2, '漢', white, nil)
	g.Put(14, 2, '\u0627', white, nil)
	if _, err := p.Paint(g); err != nil {
		t.Fatal(err)
	}
	if got, want := string(p.Missing()), "\u0627字漢"; got != want {
		t.Errorf("missing %q, want %q", got, want)
	}
	// The box of a wide character is as wide as its two cells and empty inside.
	r := cellRect(l, 2, 2, 2)
	var xs, ys []int
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if pixelAt(p.Image(), x, y) == white {
				xs, ys = append(xs, x), append(ys, y)
			}
		}
	}
	if len(xs) == 0 {
		t.Fatal("no box")
	}
	minX, maxX := slices.Min(xs), slices.Max(xs)
	if minX-r.Min.X > 3 || r.Max.X-1-maxX > 3 {
		t.Errorf("the box spans %d to %d of the cells %d to %d", minX, maxX, r.Min.X, r.Max.X-1)
	}
	if pixelAt(p.Image(), (minX+maxX)/2, (slices.Min(ys)+slices.Max(ys))/2) != (cell.RGB{}) {
		t.Error("the box is not empty")
	}
	// A narrow character has a narrower box.
	n := cellRect(l, 14, 2, 1)
	var nx []int
	for y := n.Min.Y; y < n.Max.Y; y++ {
		for x := n.Min.X; x < n.Max.X; x++ {
			if pixelAt(p.Image(), x, y) == white {
				nx = append(nx, x)
			}
		}
	}
	if len(nx) == 0 || slices.Max(nx) >= n.Max.X || slices.Min(nx) < n.Min.X {
		t.Error("the box of a narrow character is not inside its cell")
	}
}

func TestTheTriangleIsDrawnAndNotMissing(t *testing.T) {
	p := newTestPainter(t, 800, 448)
	g := blankGrid(p.Layout(), cell.RGB{})
	g.Put(3, 3, RightTriangle, white, nil)
	g.Put(5, 3, '>', white, nil)
	if _, err := p.Paint(g); err != nil {
		t.Fatal(err)
	}
	if len(p.Missing()) != 0 {
		t.Errorf("missing %q", string(p.Missing()))
	}
	l := p.Layout()
	r := cellRect(l, 3, 3, 1)
	// Wider at the left than at the right, and filled.
	count := func(x int) (n int) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			if pixelAt(p.Image(), x, y) != (cell.RGB{}) {
				n++
			}
		}
		return n
	}
	left, right := count(r.Min.X+2), count(r.Max.X-2)
	if left < l.CellH/3 || right >= left || right == 0 {
		t.Errorf("the triangle is %d pixels high at the left and %d at the right", left, right)
	}
	if pixelAt(p.Image(), r.Min.X+l.CellW/3, r.Min.Y+l.CellH/2) != white {
		t.Error("the triangle is not filled in the middle")
	}
}

func TestMissingIsSorted(t *testing.T) {
	p := newTestPainter(t, 800, 448)
	g := blankGrid(p.Layout(), cell.RGB{})
	for i, r := range []rune{'龍', '漢', '字', '한', '日', '本'} {
		g.Put(2*i, 1, r, white, nil)
	}
	if _, err := p.Paint(g); err != nil {
		t.Fatal(err)
	}
	if m := p.Missing(); !slices.IsSorted(m) || len(m) != 6 {
		t.Errorf("missing %q", string(m))
	}
}

func TestMarginsAreNeverPainted(t *testing.T) {
	p := newTestPainter(t, 1001, 777)
	l := p.Layout()
	g := blankGrid(l, red)
	rect, err := p.Paint(g)
	if err != nil {
		t.Fatal(err)
	}
	want := image.Rect(l.MarginX, l.MarginY, l.MarginX+l.Cols*l.CellW, l.MarginY+l.Rows*l.CellH)
	if rect != want {
		t.Errorf("first picture changed %v, want the grid %v", rect, want)
	}
	if again, _ := p.Paint(g); !again.Empty() {
		t.Errorf("the same grid changed %v", again)
	}
}

// randomGrid fills a grid with narrow and wide characters, shapes, characters
// no font has, and a few colours. With broken, it also holds what a grid
// should not: a second half with no first half, and a first half that is not
// wide.
func randomGrid(rng *rand.Rand, g *cell.Grid, broken bool) {
	pool := []rune("abcXYZ0 .,;:!?Wgjpq")
	pool = append(pool, '█', '▀', '▌', '░', '▒', '▚', '─', '│', '┼', '═', '╬', '▶', 'é', '·', '→')
	wide := []rune("漢字한日本龍")
	colours := []cell.RGB{{}, white, navy, red, {R: 7, G: 99, B: 200}}
	for i := range g.Cells {
		g.Cells[i] = cell.Cell{Rune: ' ', FG: colours[rng.IntN(len(colours))], BG: colours[rng.IntN(len(colours))]}
	}
	for y := 0; y < g.H; y++ {
		for x := 0; x < g.W; x++ {
			fg, bg := colours[rng.IntN(len(colours))], colours[rng.IntN(len(colours))]
			switch k := rng.IntN(10); {
			case k < 6:
				g.Put(x, y, pool[rng.IntN(len(pool))], fg, &bg)
			case k < 8:
				g.Put(x, y, wide[rng.IntN(len(wide))], fg, &bg)
			case k == 8 && broken:
				g.Cells[y*g.W+x] = cell.Cell{Rune: 0, FG: fg, BG: bg}
			}
		}
	}
}

func cloneImage(img *image.RGBA) *image.RGBA {
	c := *img
	c.Pix = slices.Clone(img.Pix)
	return &c
}

// TestRepaintingGivesTheSamePictureAsPaintingFromNothing paints a sequence of
// grids that change a few cells at a time, wide characters taking the place
// of narrow ones and the other way round, and compares each picture with the
// same grid painted by a new painter.
func TestRepaintingGivesTheSamePictureAsPaintingFromNothing(t *testing.T) {
	for _, broken := range []bool{false, true} {
		rng := rand.New(rand.NewPCG(1, 2))
		inc := newTestPainter(t, 640, 384)
		l := inc.Layout()
		g := cell.NewGrid(l.Cols, l.Rows)
		randomGrid(rng, g, broken)
		for round := 0; round < 40; round++ {
			if round%10 == 9 {
				randomGrid(rng, g, broken) // everything changes
			} else {
				// Change some cells, in a way that mixes wide and narrow.
				other := cell.NewGrid(l.Cols, l.Rows)
				randomGrid(rng, other, broken)
				for n := rng.IntN(60); n >= 0; n-- {
					x, y := rng.IntN(l.Cols-1), rng.IntN(l.Rows)
					w := 1 + rng.IntN(3)
					for k := 0; k < w && x+k < l.Cols; k++ {
						g.Cells[y*g.W+x+k] = other.Cells[y*g.W+x+k]
					}
				}
			}
			before := cloneImage(inc.Image())
			rect, err := inc.Paint(g)
			if err != nil {
				t.Fatal(err)
			}
			fresh := newTestPainter(t, 640, 384)
			if _, err := fresh.Paint(g); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(inc.Image().Pix, fresh.Image().Pix) {
				t.Fatalf("broken=%v round %d: the repainted picture differs from the one painted from nothing", broken, round)
			}
			// What did not change is outside the rectangle that was returned.
			if !outsideIs(t, before, inc.Image(), rect) {
				t.Fatalf("broken=%v round %d: pixels changed outside %v", broken, round, rect)
			}
		}
	}
}

func TestAWideCharacterReplacesANarrowOneAndBack(t *testing.T) {
	p := newTestPainter(t, 640, 384)
	l := p.Layout()
	steps := []func(g *cell.Grid){
		func(g *cell.Grid) { g.Text(10, 3, "abcdef", white, &navy) },
		func(g *cell.Grid) { g.Text(11, 3, "漢", red, &navy) },    // wide over two narrow
		func(g *cell.Grid) { g.Cells[3*g.W+12].BG = red },        // only the second cell of the wide one changes
		func(g *cell.Grid) { g.Text(12, 3, "x", white, &navy) },  // narrow over the second half
		func(g *cell.Grid) { g.Text(10, 3, "字字字", white, &red) }, // wide over wide, shifted
		func(g *cell.Grid) { g.Text(11, 3, "▶", white, &navy) },  // narrow over a wide one
		func(g *cell.Grid) { g.Fill(10, 3, 6, 1, navy) },
	}
	g := blankGrid(l, navy)
	for i, step := range steps {
		step(g)
		if _, err := p.Paint(g); err != nil {
			t.Fatal(err)
		}
		fresh := newTestPainter(t, 640, 384)
		if _, err := fresh.Paint(g); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(p.Image().Pix, fresh.Image().Pix) {
			t.Fatalf("step %d: the repainted picture differs from the one painted from nothing\n%s", i, strings.Join(g.Lines()[3:4], "\n"))
		}
	}
}

// TestMasksMadeAgainGiveTheSamePixels draws more different characters than the
// painter keeps masks for.
func TestMasksMadeAgainGiveTheSamePixels(t *testing.T) {
	p := newTestPainter(t, 640, 384)
	l := p.Layout()
	var last *cell.Grid
	next := rune(0x4e00)
	for frame := 0; frame < 4; frame++ {
		g := blankGrid(l, navy)
		for y := 0; y < g.H; y++ {
			for x := 0; x+1 < g.W; x += 2 {
				g.Put(x, y, next, white, nil)
				next++
				if (x+y)%3 == 0 {
					g.Put(x, y, 'a'+rune(x%26), red, nil) // the same few narrow ones again
				}
			}
		}
		if _, err := p.Paint(g); err != nil {
			t.Fatal(err)
		}
		last = g
	}
	fresh := newTestPainter(t, 640, 384)
	if _, err := fresh.Paint(last); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(p.Image().Pix, fresh.Image().Pix) {
		t.Error("a picture painted after the masks were dropped differs")
	}
	if len(p.masks) > maxMasks {
		t.Errorf("%d masks are kept, more than %d", len(p.masks), maxMasks)
	}
}
