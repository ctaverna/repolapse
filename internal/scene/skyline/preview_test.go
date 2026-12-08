package skyline

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// cellW and cellH are the size of a cell in a preview picture, in pixels.
const (
	cellW = 8
	cellH = 16
)

// picture draws a grid as an image, for looking at a frame without a
// terminal. Backgrounds are exact; characters are approximated by shapes
// (blocks by their shape, anything else by a dot), which is enough to judge
// colours and layout.
func picture(g *cell.Grid) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, g.W*cellW, g.H*cellH))
	set := func(x, y int, c cell.RGB) {
		img.Set(x, y, color.RGBA{c.R, c.G, c.B, 255})
	}
	for cy := 0; cy < g.H; cy++ {
		for cx := 0; cx < g.W; cx++ {
			c := g.Cells[cy*g.W+cx]
			x0, y0 := cx*cellW, cy*cellH
			for y := 0; y < cellH; y++ {
				for x := 0; x < cellW; x++ {
					set(x0+x, y0+y, c.BG)
				}
			}
			rect := func(xa, ya, xb, yb int) { // fractions of the cell, in eighths
				for y := ya * cellH / 8; y < yb*cellH/8; y++ {
					for x := xa * cellW / 8; x < xb*cellW/8; x++ {
						set(x0+x, y0+y, c.FG)
					}
				}
			}
			switch c.Rune {
			case 0, ' ':
			case '█', '■':
				rect(0, 0, 8, 8)
			case '▄':
				rect(0, 4, 8, 8)
			case '▀':
				rect(0, 0, 8, 4)
			case '▌':
				rect(0, 0, 4, 8)
			case '▐':
				rect(4, 0, 8, 8)
			case '▗':
				rect(4, 4, 8, 8)
			case '▖':
				rect(0, 4, 4, 8)
			case '▘':
				rect(0, 0, 4, 4)
			case '▝':
				rect(4, 0, 8, 4)
			case '▟':
				rect(4, 0, 8, 8)
				rect(0, 4, 8, 8)
			case '▙':
				rect(0, 0, 4, 8)
				rect(0, 4, 8, 8)
			case '▁':
				rect(0, 7, 8, 8)
			case '▂':
				rect(0, 6, 8, 8)
			case '▃':
				rect(0, 5, 8, 8)
			case '▅':
				rect(0, 3, 8, 8)
			case '▆':
				rect(0, 2, 8, 8)
			case '▇':
				rect(0, 1, 8, 8)
			case '▓', '▒', '░':
				rect(1, 1, 7, 7)
			case '┼', '╬':
				rect(3, 0, 5, 8)
				rect(0, 4, 8, 5)
			case '▔':
				rect(0, 0, 8, 1)
			case '┌':
				rect(0, 4, 8, 5)
				rect(3, 4, 5, 8)
			case '┐':
				rect(0, 4, 8, 5)
				rect(3, 4, 5, 8)
			case '▪':
				rect(2, 3, 6, 6)
			case '─', '═', '╌':
				rect(0, 4, 8, 5)
			case '╷':
				rect(3, 4, 5, 8)
			case '│', '║', '╎':
				rect(3, 0, 5, 8)
			case '▲':
				rect(3, 2, 5, 4)
				rect(2, 4, 6, 6)
			default:
				rect(3, 3, 5, 5)
			}
		}
	}
	return img
}

// TestWritePictures writes pictures of frames of the history of Go to the
// folder named by REPOLAPSE_PNG_DIR, to look at. It needs
// REPOLAPSE_TEST_GO_REPO too; it is a tool, not a check.
func TestWritePictures(t *testing.T) {
	dir, repo := os.Getenv("REPOLAPSE_PNG_DIR"), os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if dir == "" || repo == "" {
		t.Skip("REPOLAPSE_PNG_DIR and REPOLAPSE_TEST_GO_REPO are not both set")
	}
	h, err := history.Load(context.Background(), repo, history.Options{Until: "2012-03-29T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	const frames = 720
	c := New(plan.Build(h, 0), h, Schedule(h.Commits, frames), 12)
	c.SetLayout(NewLayout(120, 40))
	want := map[int]bool{5: true, 100: true, 300: true, 600: true, 720: true}
	var shotsAt []int
	for f := range want {
		shotsAt = append(shotsAt, f)
	}
	_ = shotsAt
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for f := 1; f <= frames; f++ {
		c.Update(f)
		if !want[f] {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("frame-%03d.png", f))
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, picture(c.Render(f))); err != nil {
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: commit %s, sky hour %.1f, daylight %.2f", path, c.Current().Date, c.SkyHour(), c.Daylight())
	}
}

// pullBack finds, in the history of Go, the pull-back that is the easiest to
// see: the run of frames with the camera moving that goes the furthest, at
// least six frames long.
func pullBack(t *testing.T, h *history.History, frames, w, hgt int) (start, end int) {
	t.Helper()
	c := New(plan.Build(h, 0), h, Schedule(h.Commits, frames), 12)
	c.SetLayout(NewLayout(w, hgt))
	bestScore, runStart, runScale := 0.0, 0, 0
	for f := 1; f <= frames; f++ {
		before := c.Scale()
		c.Update(f)
		moving := c.Scale() > before
		if moving && runStart == 0 {
			runStart, runScale = f, before
		}
		if runStart != 0 && (!moving || f == frames) {
			last := f - 1
			if moving {
				last = f
			}
			if score := math.Log(float64(c.Scale()) / float64(runScale)); last-runStart >= 5 && score > bestScore {
				bestScore, start, end = score, runStart, last
			}
			runStart = 0
		}
	}
	if start == 0 {
		t.Fatal("no pull-back of six frames in this history")
	}
	return start, end
}

// tile puts pictures side by side, cols to a row.
func tile(imgs []*image.RGBA, cols int) *image.RGBA {
	b := imgs[0].Bounds()
	rows := (len(imgs) + cols - 1) / cols
	const gap = 6
	out := image.NewRGBA(image.Rect(0, 0, cols*b.Dx()+(cols-1)*gap, rows*b.Dy()+(rows-1)*gap))
	for i := range out.Pix {
		out.Pix[i] = 255
	}
	for i, im := range imgs {
		x, y := (i%cols)*(b.Dx()+gap), (i/cols)*(b.Dy()+gap)
		for py := 0; py < b.Dy(); py++ {
			for px := 0; px < b.Dx(); px++ {
				out.Set(x+px, y+py, im.At(px, py))
			}
		}
	}
	return out
}

// TestWriteZoomStrips writes a strip of frames of a pull-back of the camera in
// the history of Go: six frames, left to right and top to bottom. Set REPOLAPSE_PNG_DIR and
// REPOLAPSE_TEST_GO_REPO to run it; it is a tool, not a check.
func TestWriteZoomStrips(t *testing.T) {
	dir, repo := os.Getenv("REPOLAPSE_PNG_DIR"), os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if dir == "" || repo == "" {
		t.Skip("REPOLAPSE_PNG_DIR and REPOLAPSE_TEST_GO_REPO are not both set")
	}
	const w, hgt, frames = 100, 30, 720
	h, err := history.Load(context.Background(), repo, history.Options{Until: "2012-03-29T00:00:00"})
	if err != nil {
		t.Fatal(err)
	}
	start, end := pullBack(t, h, frames, w, hgt)
	span := end - start
	shown := []int{start - 1, start, start + span/4, start + span/2, end, end + 4}
	t.Logf("pull-back from frame %d to %d; strips show frames %v", start, end, shown)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	{
		c := New(plan.Build(h, 0), h, Schedule(h.Commits, frames), 12)
		c.SetLayout(NewLayout(w, hgt))
		var imgs []*image.RGBA
		next := 0
		for f := 1; f <= shown[len(shown)-1]; f++ {
			c.Update(f)
			if f == shown[next] {
				imgs = append(imgs, picture(c.Render(f)))
				t.Logf("frame %d: scale %s, target %s, cue %.2f", f, FormatScale(c.Scale()), FormatScale(c.ScaleTarget()), c.cueStrength(f))
				next++
			}
		}
		path := filepath.Join(dir, "zoom.png")
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, tile(imgs, 3)); err != nil {
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWriteRoofGallery draws every roof, on towers of several widths and
// heights, to look at: a row of towers for each of the six roofs. Set
// REPOLAPSE_PNG_DIR to run it; it is a tool, not a check.
func TestWriteRoofGallery(t *testing.T) {
	dir := os.Getenv("REPOLAPSE_PNG_DIR")
	if dir == "" {
		t.Skip("REPOLAPSE_PNG_DIR is not set")
	}
	c := richCity(120, 40, 100, 30)
	c.maxFloors = 8 // a tower of 4.4 floors is tall
	type tower struct {
		wd, variant int
		shown       float64
	}
	towers := []tower{{8, 0, 3}, {8, 1, 3.375}, {8, 2, 3.75}, {6, 0, 3.5}, {4, 0, 3.25}, {8, 0, 6.5}, {10, 1, 3.125}, {3, 0, 3}}
	const bandH, gap = 13, 3
	width := gap
	for _, tw := range towers {
		width += tw.wd + gap
	}
	g := cell.NewGrid(width, bandH*roofKinds)
	for y := 0; y < g.H; y++ {
		g.Fill(0, y, g.W, 1, cell.Lerp(cell.RGB{R: 40, G: 36, B: 90}, cell.RGB{R: 200, G: 120, B: 90}, float64(y%bandH)/float64(bandH)))
	}
	body := cell.RGB{R: 110, G: 96, B: 128}
	for kind := 0; kind < roofKinds; kind++ {
		base := kind*bandH + bandH - 2
		g.Fill(0, base+1, g.W, 1, cell.RGB{R: 46, G: 46, B: 52})
		x := gap
		for _, tw := range towers {
			b := &Building{Width: tw.wd, Shown: tw.shown, Style: styleFor(kind, tw.variant)}
			whole := int(math.Floor(tw.shown))
			eighths := int(math.Round((tw.shown - float64(whole)) * 8))
			g.Fill(x, base-whole+1, tw.wd, whole, body)
			for fl := 0; fl < whole; fl++ {
				for wx := 1; wx < tw.wd-1; wx += 2 {
					g.Put(x+wx, base-fl, '■', cell.RGB{R: 70, G: 80, B: 106}, nil)
				}
			}
			c.drawRoof(g, b, x, base, whole, eighths, body, 1, 0)
			x += tw.wd + gap
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(dir, "roofs.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, picture(g)); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}
