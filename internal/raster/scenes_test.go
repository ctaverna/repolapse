package raster

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/replay"
)

var update = flag.Bool("update", false, "write the golden hashes of testdata/golden.txt")

// TestEverySymbolOfTheScenesCanBeDrawn renders every style with everything on,
// in a large and a small picture, and checks that each character the program
// writes is either drawn as a shape or has a glyph in the built-in font. The
// history has ASCII names only, so what is left is the program's own symbols.
func TestEverySymbolOfTheScenesCanBeDrawn(t *testing.T) {
	h := testHistory()
	seen := map[rune]bool{}
	for _, style := range replay.Styles {
		for _, size := range [][2]int{{1920, 1080}, {640, 384}, {1080, 1920}} {
			l, err := NewLayout(size[0], size[1])
			if err != nil {
				t.Fatal(err)
			}
			rp, err := testReplay(h, style, l, 6, 12)
			if err != nil {
				t.Fatal(err)
			}
			look := rp.Look()
			look.Highlight = "Ada"
			rp.SetLook(look)
			for step := 1; step <= rp.Steps(); step++ {
				runesOf(rp.Grid(step), seen)
			}
		}
	}
	tf, err := builtIn(Layout{CellW: 12, CellH: 24})
	if err != nil {
		t.Fatal(err)
	}
	var cannot []rune
	for r := range seen {
		if r == 0 || r == ' ' || isShape(r) || r == RightTriangle || tf.has(r) {
			continue
		}
		cannot = append(cannot, r)
	}
	slices.Sort(cannot)
	if len(cannot) > 0 {
		t.Errorf("the scenes write symbols that cannot be drawn: %q (add a shape to raster and web/painter.js, or use another symbol)", string(cannot))
	}
	if !seen[RightTriangle] {
		t.Error("no scene wrote the triangle: this test no longer checks it")
	}
	if len(seen) < 40 {
		t.Errorf("only %d different characters were written: the scenes were not rendered", len(seen))
	}
}

// TestTheTriangleIsNotInTheBuiltInFont documents why it is drawn as a shape.
func TestTheTriangleIsNotInTheBuiltInFont(t *testing.T) {
	tf, err := builtIn(Layout{CellW: 12, CellH: 24})
	if err != nil {
		t.Fatal(err)
	}
	if tf.has(RightTriangle) {
		t.Error("Go Mono has the triangle now: it can be taken from the font")
	}
}

// goldenFrame paints the frame of a style at three tenths of its way and
// gives the hash of the pixels.
func goldenFrame(t *testing.T, style string) string {
	t.Helper()
	l, err := NewLayout(800, 448)
	if err != nil {
		t.Fatal(err)
	}
	rp, err := testReplay(testHistory(), style, l, 6, 12)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPainter(l)
	if err != nil {
		t.Fatal(err)
	}
	at := rp.Frames() * 6 / 10
	// Paint every frame on the way, as a file does, so that the repainting
	// of changed cells is part of what is checked.
	for step := 1; step <= at; step++ {
		if _, err := p.Paint(rp.Grid(step)); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256(p.Image().Pix)
	return hex.EncodeToString(sum[:])
}

// TestGoldenFrames compares one frame of each style with the hash of the
// pixels kept in testdata/golden.txt. It fails when the pictures change; run
// the test with -update after a change that is meant to.
func TestGoldenFrames(t *testing.T) {
	file := filepath.Join("testdata", "golden.txt")
	got := map[string]string{}
	var out strings.Builder
	for _, style := range replay.Styles {
		got[style] = goldenFrame(t, style)
		fmt.Fprintf(&out, "%s %s\n", style, got[style])
	}
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (run the test with -update to write it)", err)
	}
	want := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n") {
		style, sum, _ := strings.Cut(line, " ")
		want[style] = sum
	}
	for _, style := range replay.Styles {
		if got[style] != want[style] {
			t.Errorf("%s: the frame changed: pixels hash %s, golden %s (run with -update if it is meant to)", style, got[style], want[style])
		}
	}
}

// TestFramesAreTheSameTwice paints the same frames twice, in two
// painters, and compares: any use of the order of a map would show here with
// the random order Go gives each map.
func TestFramesAreTheSameTwice(t *testing.T) {
	for _, style := range replay.Styles {
		if a, b := goldenFrame(t, style), goldenFrame(t, style); a != b {
			t.Errorf("%s: two runs give different pictures", style)
		}
	}
}
