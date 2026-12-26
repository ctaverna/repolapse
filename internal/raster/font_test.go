package raster

import (
	"bytes"
	"encoding/binary"
	"image"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/ctaverna/repolapse/internal/cell"
)

// onlyFont is a painter that draws with the font alone: the built-in one is
// taken away, so that a character the font has is not drawn by it. Go Regular
// serves as the font of the test: every system has it, as part of the program.
func onlyFont(t testing.TB, l Layout, f *Font) *Painter {
	t.Helper()
	p, err := NewPainter(l, WithFont(f))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.faces) != 2 {
		t.Fatalf("%d fonts", len(p.faces))
	}
	p.faces = p.faces[1:]
	return p
}

func writeFile(t testing.TB, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFontRefusesWhatIsNotAFont(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"missing":   filepath.Join(dir, "none.ttf"),
		"folder":    dir,
		"empty":     writeFile(t, "empty.ttf", nil),
		"text":      writeFile(t, "text.ttf", []byte("this is not a font, though it is called one\n")),
		"truncated": writeFile(t, "cut.ttf", goregular.TTF[:1500]),
		"header":    writeFile(t, "head.otf", goregular.TTF[:12]),
		"zeros":     writeFile(t, "zero.ttc", make([]byte, 4096)),
		"png":       writeFile(t, "x.ttf", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")),
	}
	for name, path := range cases {
		f, err := LoadFont(path)
		if err == nil || f != nil {
			t.Errorf("%s: no error", name)
		}
	}
	if f, err := LoadFont(writeFile(t, "ok.ttf", goregular.TTF)); err != nil || f == nil {
		t.Errorf("a font: %v", err)
	}
}

func TestFontFilesAreLimited(t *testing.T) {
	if MaxFontFile != 64<<20 {
		t.Errorf("the limit is %d", MaxFontFile)
	}
	// A file one byte over the limit is refused without being parsed, a sparse
	// file keeps the test short.
	path := filepath.Join(t.TempDir(), "big.ttf")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxFontFile + 1); err != nil {
		_ = f.Close()
		t.Skipf("no sparse file here: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFont(path); err == nil || !strings.Contains(err.Error(), "larger than 64 MB") {
		t.Errorf("error %v", err)
	}
}

// collection wraps a TrueType font in a font collection of one.
func collection(ttf []byte) []byte {
	const head = 16
	out := make([]byte, head, head+len(ttf))
	copy(out, "ttcf")
	binary.BigEndian.PutUint32(out[4:], 0x00010000)
	binary.BigEndian.PutUint32(out[8:], 1)
	binary.BigEndian.PutUint32(out[12:], head)
	out = append(out, ttf...)
	tables := int(binary.BigEndian.Uint16(out[head+4:]))
	for i := 0; i < tables; i++ {
		off := head + 12 + 16*i + 8 // offset of the table, from the start of the file
		binary.BigEndian.PutUint32(out[off:], binary.BigEndian.Uint32(out[off:])+head)
	}
	return out
}

func TestACollectionGivesItsFirstFont(t *testing.T) {
	ttc, err := ParseFont(collection(goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	ttf, err := ParseFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	l, _ := NewLayout(640, 384)
	g := blankGrid(l, cell.RGB{})
	for i, r := range "aÉgW@ñ" {
		g.Put(4+2*i, 4, r, white, nil)
	}
	var pix [2][]byte
	for i, f := range []*Font{ttc, ttf} {
		p := onlyFont(t, l, f)
		if _, err := p.Paint(g); err != nil {
			t.Fatal(err)
		}
		pix[i] = p.Image().Pix
		if len(p.Missing()) != 0 {
			t.Errorf("%q is missing", string(p.Missing()))
		}
	}
	if !bytes.Equal(pix[0], pix[1]) {
		t.Error("a font in a collection draws differently from the same font alone")
	}
}

func TestTheFontFillsInWhatTheBuiltInOneLacks(t *testing.T) {
	f, err := ParseFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	l, _ := NewLayout(640, 384)
	g := blankGrid(l, cell.RGB{})
	g.Put(4, 4, 'é', white, nil)

	// No font at all: the character is an empty box and is counted.
	none, err := NewPainter(l)
	if err != nil {
		t.Fatal(err)
	}
	none.faces = nil
	if _, err := none.Paint(g); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(none.Missing(), []rune{'é'}) {
		t.Fatalf("missing %q without a font", string(none.Missing()))
	}
	with := onlyFont(t, l, f)
	if _, err := with.Paint(g); err != nil {
		t.Fatal(err)
	}
	if len(with.Missing()) != 0 {
		t.Errorf("missing %q with the font", string(with.Missing()))
	}
	if bytes.Equal(with.Image().Pix, none.Image().Pix) {
		t.Error("the font changed nothing")
	}

	// With both, what the built-in font has is drawn by it, and the order is
	// the built-in font first.
	g2 := blankGrid(l, cell.RGB{})
	g2.Put(4, 4, 'a', white, nil)
	a, _ := NewPainter(l)
	b, _ := NewPainter(l, WithFont(f))
	_, _ = a.Paint(g2)
	_, _ = b.Paint(g2)
	if !bytes.Equal(a.Image().Pix, b.Image().Pix) {
		t.Error("a character of the built-in font is drawn with the other font")
	}
}

func TestAGlyphWiderThanItsCellsIsScaledDown(t *testing.T) {
	reg, err := ParseFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	l := Layout{CellW: 12, CellH: 24}
	tf, err := newTypeface(reg.font, l)
	if err != nil {
		t.Fatal(err)
	}
	// 'W' and 'M' are wider than half a line in a proportional font, and are
	// wider than the cell at this size.
	for _, r := range []rune{'W', 'M', '@', 'm'} {
		adv, _ := tf.face.GlyphAdvance(r)
		if adv.Round() <= l.CellW {
			t.Fatalf("%c is not wider than the cell (%v): the test needs another character", r, adv)
		}
		m := image.NewAlpha(image.Rect(0, 0, l.CellW, l.CellH))
		if !tf.draw(m, r, l.CellW, l.CellH) {
			t.Fatalf("%c cannot be drawn", r)
		}
		first, last := l.CellW, -1
		for y := 0; y < l.CellH; y++ {
			for x := 0; x < l.CellW; x++ {
				if m.Pix[y*m.Stride+x] != 0 {
					first, last = min(first, x), max(last, x)
				}
			}
		}
		// The whole glyph is there, not its left part: it spans most of the cell.
		if last < 0 || last-first+1 < l.CellW*6/10 {
			t.Errorf("%c: ink from %d to %d in a cell of %d", r, first, last, l.CellW)
		}
		// And the glyph is not the one that is cut off at the right edge.
		if last == l.CellW-1 && first == 0 && r != 'W' && r != 'M' {
			t.Logf("%c fills the cell", r)
		}
	}
}

func TestDamagedFontsNeverPanic(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	l, _ := NewLayout(640, 384)
	runes := []rune("aWmM@gjQ0123456789.,;:!?ÀÉñüßæøçÞ")
	runes = append(runes, 0x100, 0x131, 0x152, 0x2022, 0x20ac, 0x3b1, 0x416, 0x4e2d, 0x1f600, 0x10ffff)
	loaded := 0
	for i := 0; i < 250; i++ {
		data := slices.Clone(goregular.TTF)
		if i%7 == 0 {
			data = data[:rng.IntN(len(data))] // cut short
		}
		for k := rng.IntN(12); k >= 0; k-- {
			// Half of the damage is in the tables at the start, half anywhere.
			pos := rng.IntN(len(data))
			if k%2 == 0 {
				pos = rng.IntN(min(len(data), 2048))
			}
			if pos < len(data) {
				data[pos] = byte(rng.IntN(256))
			}
		}
		f, err := ParseFont(data)
		if err != nil {
			continue
		}
		loaded++
		p, err := NewPainter(l, WithFont(f))
		if err != nil {
			continue
		}
		g := blankGrid(l, cell.RGB{})
		for j, r := range runes {
			g.Put(2+j%70, 2+j/70*2, r, white, nil)
		}
		if _, err := p.Paint(g); err != nil {
			t.Fatal(err)
		}
		for _, m := range p.masks {
			if m.Rect.Dx() > 2*l.CellW || m.Rect.Dy() != l.CellH {
				t.Fatalf("a mask of %v", m.Rect)
			}
		}
	}
	if loaded == 0 {
		t.Error("no damaged font could be read at all: the test checks nothing")
	}
}

func TestAGlyphWithAHugeOutlineIsAnEmptyBox(t *testing.T) {
	reg, err := ParseFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	// A glyph that is much taller than the mask it is given is refused.
	tf, err := newTypeface(reg.font, Layout{CellW: 12, CellH: 24})
	if err != nil {
		t.Fatal(err)
	}
	m := image.NewAlpha(image.Rect(0, 0, 100, 1))
	if tf.draw(m, 'W', 100, 1) {
		t.Error("a glyph far larger than its mask was drawn")
	}
}

func TestWithFontPanicIsAnError(t *testing.T) {
	// A font with nothing in it is no font.
	if _, err := ParseFont(nil); err == nil {
		t.Error("an empty font")
	}
	l, _ := NewLayout(640, 384)
	if _, err := NewPainter(l, WithFont(&Font{})); err == nil {
		t.Error("a font that was never read was accepted")
	}
}
