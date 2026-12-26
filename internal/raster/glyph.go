package raster

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The size of the font is 5/6 of the height of a cell. Go Mono is 0.6 of its
// size wide, so a character is half a cell height wide, which is one cell.
const fontSizeNum, fontSizeDen = 5, 6

// The baseline is at 78/100 of the height of a cell.
const baselineNum, baselineDen = 78, 100

// typeface is a font made ready to draw characters at the size of a cell.
type typeface struct {
	font *opentype.Font
	size float64 // in pixels
	face font.Face
	buf  sfnt.Buffer
}

// faceSize is the size of the font, in pixels, for a layout.
func faceSize(l Layout) float64 { return float64(l.CellH) * fontSizeNum / fontSizeDen }

func newFace(f *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// newTypeface makes a font ready for the cells of a layout. A font from a
// file can be broken in ways that make the library panic: that is an error.
func newTypeface(f *opentype.Font, l Layout) (tf *typeface, err error) {
	defer func() {
		if r := recover(); r != nil {
			tf, err = nil, fmt.Errorf("the font cannot be used (%v)", r)
		}
	}()
	size := faceSize(l)
	face, err := newFace(f, size)
	if err != nil {
		return nil, err
	}
	return &typeface{font: f, size: size, face: face}, nil
}

// builtIn is Go Mono, at the size of the cells of the layout.
func builtIn(l Layout) (*typeface, error) {
	f, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	return newTypeface(f, l)
}

// has tells whether the font has a glyph for r.
func (t *typeface) has(r rune) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	g, err := t.font.GlyphIndex(&t.buf, r)
	return err == nil && g != 0
}

// maxInk is how many times the size of its cells the outline of a glyph may
// be. A font that says more is broken or hostile, and the glyph would be
// drawn in a mask of that size before it is cut to the cells.
const maxInk = 8

// draw draws r in a mask of w by h pixels, centred in it with whole pixels. A
// glyph wider than the mask is made smaller to fit. It says whether the glyph
// could be drawn: a glyph that cannot be loaded, because the font is damaged,
// gives false and never a panic.
func (t *typeface) draw(m *image.Alpha, r rune, w, h int) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	face := t.face
	adv, ok := face.GlyphAdvance(r)
	if !ok {
		return false
	}
	if slot := fixed.I(w); adv > slot {
		small, err := newFace(t.font, t.size*float64(slot)/float64(adv))
		if err != nil {
			return false
		}
		face = small
		if adv, ok = face.GlyphAdvance(r); !ok {
			return false
		}
	}
	bounds, _, ok := face.GlyphBounds(r)
	if !ok || bounds.Max.X-bounds.Min.X > fixed.I(maxInk*w) || bounds.Max.Y-bounds.Min.Y > fixed.I(maxInk*h) {
		return false
	}
	dot := fixed.Point26_6{
		X: fixed.I(((fixed.I(w) - adv) / 2).Round()),
		Y: fixed.I((h*baselineNum + baselineDen/2) / baselineDen),
	}
	dr, mask, maskp, _, ok := face.Glyph(dot, r)
	if !ok {
		return false
	}
	draw.DrawMask(m, dr, image.Opaque, image.Point{}, mask, maskp, draw.Over)
	return true
}

// boxMask is the empty box drawn for a character that no font has: an outline
// the width of the cells of the character.
func boxMask(w, h int) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	inset := max(1, h/12)
	thick := max(1, h/16)
	x0, x1 := inset, w-inset
	y0, y1 := h/5, h-h/5
	if x1-x0 < 2*thick+1 || y1-y0 < 2*thick+1 {
		return m
	}
	on := color.Alpha{A: 255}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if x < x0+thick || x >= x1-thick || y < y0+thick || y >= y1-thick {
				m.SetAlpha(x, y, on)
			}
		}
	}
	return m
}

// triangleMask is the mask of the right-pointing triangle: a triangle with
// its base on the left and its point on the right, in the middle of the cell,
// with the edges smoothed by counting 4x4 samples in every pixel. It is done
// in whole numbers so that it is the same on every machine.
func triangleMask(w, h int) *image.Alpha {
	const s = 4
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	// The triangle in samples, doubled so that a sample is at its middle.
	lx, rx := 2*(w*s/8), 2*(w*s*7/8)
	ty, by := 2*(h*s/4), 2*(h*s*3/4)
	mid := ty + by
	// A sample is inside when its distance from the base, on the width the
	// triangle has at its height, is less than that width.
	tall := by - ty
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			n := 0
			for sy := 0; sy < s; sy++ {
				y := 2*(py*s+sy) + 1
				if y <= ty || y >= by {
					continue
				}
				span := tall - abs(2*y-mid)
				for sx := 0; sx < s; sx++ {
					x := 2*(px*s+sx) + 1
					if x > lx && (x-lx)*tall < (rx-lx)*span {
						n++
					}
				}
			}
			m.Pix[py*m.Stride+px] = uint8((n*255 + s*s/2) / (s * s))
		}
	}
	return m
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
