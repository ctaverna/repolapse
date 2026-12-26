package raster

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/ctaverna/repolapse/internal/cell"
)

// maxMasks is how many glyph masks are kept. A history can hold any number of
// different characters; when the limit is reached the masks are made again as
// they are needed, which does not change a pixel.
const maxMasks = 4096

// slot is what was drawn at one cell: the cell, or the two cells of a wide
// character, as a unit. Two slots are equal when they give the same pixels.
type slot struct {
	a, b cell.Cell // b is the second cell of a wide character
	span uint8     // 0: nothing drawn yet; 1 or 2 cells
	part uint8     // 0 for the first cell of the unit, 1 for the second
}

type maskKey struct {
	r    rune
	span int
}

// Painter draws grids on a picture. It keeps what it drew and, for the next
// grid, repaints only the cells that differ: the picture is the same as if
// it were painted from nothing.
type Painter struct {
	l       Layout
	img     *image.RGBA
	prev    []slot
	faces   []*typeface
	masks   map[maskKey]*image.Alpha
	missing map[rune]struct{}
}

// An Option changes how a painter is made.
type Option func(*Painter) error

// WithFont adds a font, for the characters that the built-in one does not
// have.
func WithFont(f *Font) Option {
	return func(p *Painter) error {
		if f == nil || f.font == nil {
			return errors.New("font: there is no font")
		}
		tf, err := newTypeface(f.font, p.l)
		if err != nil {
			return fmt.Errorf("font: %w", err)
		}
		p.faces = append(p.faces, tf)
		return nil
	}
}

// NewPainter makes a painter for pictures of the layout, with the built-in
// font and then the fonts of the options. The picture starts black.
func NewPainter(l Layout, opts ...Option) (*Painter, error) {
	tf, err := builtIn(l)
	if err != nil {
		return nil, fmt.Errorf("built-in font: %w", err)
	}
	p := &Painter{
		l:       l,
		img:     image.NewRGBA(image.Rect(0, 0, l.Width, l.Height)),
		prev:    make([]slot, l.Cols*l.Rows),
		faces:   []*typeface{tf},
		masks:   map[maskKey]*image.Alpha{},
		missing: map[rune]struct{}{},
	}
	fill(p.img, p.img.Rect, cell.RGB{})
	for _, o := range opts {
		if err := o(p); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Layout is the layout of the pictures.
func (p *Painter) Layout() Layout { return p.l }

// Image is the picture. It is changed by the next Paint.
func (p *Painter) Image() *image.RGBA { return p.img }

// Missing lists, in order of code point, the characters drawn so far for
// which no font had a glyph, so that an empty box was drawn.
func (p *Painter) Missing() []rune {
	out := make([]rune, 0, len(p.missing))
	for r := range p.missing {
		out = append(out, r)
	}
	slices.Sort(out)
	return out
}

// Paint draws a grid on the picture and returns the rectangle, in pixels, that
// covers every cell that was drawn again; it is empty when the grid is the
// one drawn before. The first grid is drawn whole, but not the margins.
func (p *Painter) Paint(g *cell.Grid) (image.Rectangle, error) {
	if g == nil || g.W != p.l.Cols || g.H != p.l.Rows || len(g.Cells) != g.W*g.H {
		return image.Rectangle{}, fmt.Errorf("the grid does not have the %dx%d cells of the picture", p.l.Cols, p.l.Rows)
	}
	var changed image.Rectangle
	for y := 0; y < g.H; y++ {
		for x := 0; x < g.W; {
			i := y*g.W + x
			s := slot{a: g.Cells[i], span: 1}
			if s.a.Rune != 0 && x+1 < g.W && g.Cells[i+1].Rune == 0 {
				s.b, s.span = g.Cells[i+1], 2
			}
			second := s
			second.part = 1
			if p.prev[i] != s || (s.span == 2 && p.prev[i+1] != second) {
				p.prev[i] = s
				if s.span == 2 {
					p.prev[i+1] = second
				}
				changed = changed.Union(p.paintSlot(x, y, s))
			}
			x += int(s.span)
		}
	}
	return changed, nil
}

// paintSlot draws a cell or a wide character, whatever was there, and returns
// the rectangle it covers.
func (p *Painter) paintSlot(x, y int, s slot) image.Rectangle {
	cw, ch := p.l.CellW, p.l.CellH
	span := int(s.span)
	x0, y0 := p.l.MarginX+x*cw, p.l.MarginY+y*ch
	r := image.Rect(x0, y0, x0+span*cw, y0+ch)
	fill(p.img, image.Rect(x0, y0, x0+cw, y0+ch), s.a.BG)
	if span == 2 {
		fill(p.img, image.Rect(x0+cw, y0, x0+2*cw, y0+ch), s.b.BG)
	}
	switch c := s.a.Rune; {
	case c == 0 || c == ' ':
	case isShape(c):
		p.paintShape(x0, y0, shapes[c], s.a)
	default:
		p.paintGlyph(x0, y0, p.mask(c, span), s.a.FG)
	}
	return r
}

func isShape(r rune) bool {
	_, ok := shapes[r]
	return ok
}

// paintShape draws the rectangles of a shape in the cell whose corner is at
// x0, y0.
func (p *Painter) paintShape(x0, y0 int, sh Shape, c cell.Cell) {
	col := c.FG
	if sh.Alpha < 1 {
		col = cell.RGB{R: shade(c.BG.R, c.FG.R, sh.Alpha), G: shade(c.BG.G, c.FG.G, sh.Alpha), B: shade(c.BG.B, c.FG.B, sh.Alpha)}
	}
	for _, rc := range sh.Rects {
		left, top, right, bottom := rc.pixels(p.l.CellW, p.l.CellH)
		fill(p.img, image.Rect(x0+left, y0+top, x0+right, y0+bottom), col)
	}
}

// shade is bg + (fg - bg) * alpha, rounded as Math.round does.
func shade(bg, fg uint8, alpha float64) uint8 {
	return uint8(round(float64(bg) + (float64(fg)-float64(bg))*alpha))
}

// paintGlyph blends the text colour into the picture, in the shape of the mask.
func (p *Painter) paintGlyph(x0, y0 int, m *image.Alpha, fg cell.RGB) {
	b := m.Rect
	for yy := 0; yy < b.Dy(); yy++ {
		row := m.Pix[yy*m.Stride : yy*m.Stride+b.Dx()]
		o := p.img.PixOffset(x0, y0+yy)
		for _, a := range row {
			if a != 0 {
				px := p.img.Pix[o : o+3 : o+3]
				px[0], px[1], px[2] = mix(px[0], fg.R, a), mix(px[1], fg.G, a), mix(px[2], fg.B, a)
			}
			o += 4
		}
	}
}

// mix is a at t = 0 and b at t = 255.
func mix(a, b, t uint8) uint8 {
	return uint8((int(a)*(255-int(t)) + int(b)*int(t) + 127) / 255)
}

// fill paints a rectangle in one colour.
func fill(img *image.RGBA, r image.Rectangle, c cell.RGB) {
	r = r.Intersect(img.Rect)
	if r.Empty() {
		return
	}
	o := img.PixOffset(r.Min.X, r.Min.Y)
	row := img.Pix[o : o+4*r.Dx()]
	for i := 0; i < len(row); i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, 255
	}
	for y := r.Min.Y + 1; y < r.Max.Y; y++ {
		o = img.PixOffset(r.Min.X, y)
		copy(img.Pix[o:o+len(row)], row)
	}
}

// mask gives the mask of a character in span cells: the triangle, the glyph of
// the first font that has one, or the empty box.
func (p *Painter) mask(r rune, span int) *image.Alpha {
	k := maskKey{r, span}
	if m, ok := p.masks[k]; ok {
		return m
	}
	w, h := span*p.l.CellW, p.l.CellH
	m := p.glyphMask(r, w, h)
	if len(p.masks) >= maxMasks {
		clear(p.masks)
	}
	p.masks[k] = m
	return m
}

// glyphMask draws the character with the first font that has it and can draw
// it, or makes the empty box.
func (p *Painter) glyphMask(r rune, w, h int) *image.Alpha {
	if r == RightTriangle {
		return triangleMask(w, h)
	}
	for _, tf := range p.faces {
		if !tf.has(r) {
			continue
		}
		m := image.NewAlpha(image.Rect(0, 0, w, h))
		if tf.draw(m, r, w, h) {
			return m
		}
	}
	p.missing[r] = struct{}{}
	return boxMask(w, h)
}
