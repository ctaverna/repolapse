package gif

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	stdgif "image/gif"
	"io"
	"math/rand/v2"
	"runtime"
	"testing"
)

// canvas is a picture of w by h in one colour.
func canvas(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

func rect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func copyOf(img *image.RGBA) *image.RGBA {
	c := image.NewRGBA(img.Rect)
	copy(c.Pix, img.Pix)
	return c
}

// decode reads a GIF with the standard library and draws each frame over the
// one before, as a viewer does, giving the picture after each frame.
func decode(t testing.TB, data []byte) (*stdgif.GIF, []*image.RGBA) {
	t.Helper()
	g, err := stdgif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the standard library cannot decode the GIF: %v", err)
	}
	screen := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	var shown []*image.RGBA
	for i, f := range g.Image {
		if g.Disposal[i] != stdgif.DisposalNone {
			t.Fatalf("frame %d has disposal %d, want none", i, g.Disposal[i])
		}
		draw.Draw(screen, f.Bounds(), f, f.Bounds().Min, draw.Over)
		shown = append(shown, copyOf(screen))
	}
	return g, shown
}

func sameRGB(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
			return false
		}
	}
	return true
}

func sum(ds []int) (n int) {
	for _, d := range ds {
		n += d
	}
	return n
}

var palette40 = func() []color.RGBA {
	var cs []color.RGBA
	for i := 0; i < 40; i++ {
		cs = append(cs, color.RGBA{R: uint8(i * 6), G: uint8(255 - i*5), B: uint8(i * i % 256), A: 255})
	}
	return cs
}()

// movie is frames of 120x80 that change a few rectangles at a time, with some
// frames the same as the one before, each with at most 40 colours.
func movie() (frames []*image.RGBA, rects []image.Rectangle) {
	rng := rand.New(rand.NewPCG(3, 4))
	img := canvas(120, 80, palette40[0])
	for i := 0; i < 30; i++ {
		var changed image.Rectangle
		if i%5 != 3 { // frames 3, 8, ... repeat the one before
			for k := 0; k <= rng.IntN(3); k++ {
				x, y := rng.IntN(100), rng.IntN(60)
				r := image.Rect(x, y, x+1+rng.IntN(20), y+1+rng.IntN(20))
				rect(img, r, palette40[rng.IntN(len(palette40))])
				changed = changed.Union(r)
			}
		}
		frames = append(frames, copyOf(img))
		rects = append(rects, changed)
	}
	return frames, rects
}

func write(t testing.TB, fps int, frames []*image.RGBA, rects []image.Rectangle) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewWriter(&buf, frames[0].Rect.Dx(), frames[0].Rect.Dy(), fps)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range frames {
		if err := w.Add(f, rects[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodedFramesAreTheFramesAdded(t *testing.T) {
	frames, rects := movie()
	data := write(t, 12, frames, rects)
	g, shown := decode(t, data)
	if g.LoopCount != 0 {
		t.Errorf("loop count %d, want 0 (for ever)", g.LoopCount)
	}
	if g.Config.Width != 120 || g.Config.Height != 80 {
		t.Errorf("size %dx%d", g.Config.Width, g.Config.Height)
	}
	// One GIF frame for each run of equal video frames.
	var starts []int
	for i, f := range frames {
		if i == 0 || !sameRGB(f, frames[i-1]) {
			starts = append(starts, i)
		}
	}
	if len(shown) != len(starts) {
		t.Fatalf("%d frames in the GIF, want %d", len(shown), len(starts))
	}
	for k, i := range starts {
		if !sameRGB(shown[k], frames[i]) {
			t.Errorf("GIF frame %d is not video frame %d", k, i)
		}
	}
	if got, want := sum(g.Delay), (200*len(frames)+12)/24; got != want {
		t.Errorf("delays add up to %d, want %d", got, want)
	}
}

func TestFramesHoldOnlyWhatChanged(t *testing.T) {
	frames, rects := movie()
	data := write(t, 12, frames, rects)
	g, _ := decode(t, data)
	if b := g.Image[0].Bounds(); b != image.Rect(0, 0, 120, 80) {
		t.Errorf("the first frame is %v, want the whole picture", b)
	}
	k := 1
	for i := 1; i < len(frames); i++ {
		if sameRGB(frames[i], frames[i-1]) {
			continue
		}
		// The tightest rectangle that holds the pixels that differ.
		var want image.Rectangle
		for y := 0; y < 80; y++ {
			for x := 0; x < 120; x++ {
				if frames[i].RGBAAt(x, y) != frames[i-1].RGBAAt(x, y) {
					want = want.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		f := g.Image[k]
		if f.Bounds() != want {
			t.Errorf("frame %d holds %v, want %v", i, f.Bounds(), want)
		}
		// Pixels that did not change are transparent.
		for y := want.Min.Y; y < want.Max.Y; y++ {
			for x := want.Min.X; x < want.Max.X; x++ {
				same := frames[i].RGBAAt(x, y) == frames[i-1].RGBAAt(x, y)
				_, _, _, a := f.At(x, y).RGBA()
				if same != (a == 0) {
					t.Fatalf("frame %d at %d,%d: unchanged=%v but alpha %d", i, x, y, same, a)
				}
			}
		}
		k++
	}
}

func TestDelaysDoNotAddUpTheRoundingError(t *testing.T) {
	for _, fps := range []int{1, 7, 12, 24, 25, 30, 48, 50} {
		w := &Writer{fps: fps}
		total := 0
		for n := 1; n <= 3000; n++ {
			d := w.delay(n)
			if d < 100/fps || d > 100/fps+1 {
				t.Fatalf("fps %d frame %d: delay %d", fps, n, d)
			}
			if d < 2 {
				t.Fatalf("fps %d frame %d: delay %d is below the 2 hundredths players keep to", fps, n, d)
			}
			total += d
			if want := (200*n + fps) / (2 * fps); total != want {
				t.Fatalf("fps %d after %d frames: %d, want round(100·n/fps) = %d", fps, n, total, want)
			}
		}
	}
	// 12 frames a second: eight or nine hundredths.
	w := &Writer{fps: 12}
	if got := []int{w.delay(1), w.delay(2), w.delay(3), w.delay(12)}; got[0] != 8 || got[1] != 9 || got[2] != 8 {
		t.Errorf("delays %v", got)
	}
}

func TestTotalOfDelaysWithEqualFrames(t *testing.T) {
	frames, rects := movie()
	for _, fps := range []int{1, 7, 12, 24, 50} {
		g, _ := decode(t, write(t, fps, frames, rects))
		if got, want := sum(g.Delay), (200*len(frames)+fps)/(2*fps); got != want {
			t.Errorf("fps %d: delays add up to %d, want %d", fps, got, want)
		}
	}
}

func TestAVeryLongStillIsSplitAtTheLongestDelay(t *testing.T) {
	img := canvas(16, 16, palette40[3])
	var buf bytes.Buffer
	w, err := NewWriter(&buf, 16, 16, 1)
	if err != nil {
		t.Fatal(err)
	}
	const n = 5000 // a second each: 500,000 hundredths
	for i := 0; i < n; i++ {
		if err := w.Add(img, image.Rect(0, 0, 16, 16)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	g, shown := decode(t, buf.Bytes())
	if got := sum(g.Delay); got != 100*n {
		t.Errorf("delays add up to %d, want %d", got, 100*n)
	}
	if len(g.Image) < 8 {
		t.Errorf("%d frames: a delay must fit in 16 bits", len(g.Image))
	}
	for i, d := range g.Delay {
		if d > 65535 {
			t.Errorf("frame %d has delay %d", i, d)
		}
	}
	for i, s := range shown {
		if !sameRGB(s, img) {
			t.Errorf("the picture after frame %d changed", i)
		}
	}
}

func TestSamePixelsGiveTheSameBytes(t *testing.T) {
	// A frame with many colours, so that a map would show its order.
	img := image.NewRGBA(image.Rect(0, 0, 200, 150))
	rng := rand.New(rand.NewPCG(9, 9))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)), 255
	}
	second := copyOf(img)
	rect(second, image.Rect(20, 20, 90, 80), color.RGBA{A: 255})
	frames := []*image.RGBA{img, second, second, img}
	rects := []image.Rectangle{{}, image.Rect(20, 20, 90, 80), {}, image.Rect(20, 20, 90, 80)}
	first := write(t, 12, frames, rects)
	for i := 0; i < 5; i++ {
		if again := write(t, 12, frames, rects); !bytes.Equal(first, again) {
			t.Fatalf("run %d wrote other bytes", i)
		}
	}
}

func TestACoarserRectangleGivesTheSameFile(t *testing.T) {
	frames, rects := movie()
	whole := make([]image.Rectangle, len(rects))
	for i := range whole {
		whole[i] = frames[0].Rect
	}
	if !bytes.Equal(write(t, 12, frames, rects), write(t, 12, frames, whole)) {
		t.Error("the file depends on the rectangle given, which is only a hint")
	}
}

func TestMoreThan255ColoursAreReducedAndTheRestIsKept(t *testing.T) {
	// A sky: a gradient with a different colour on every row.
	sky := image.NewRGBA(image.Rect(0, 0, 160, 500))
	for y := 0; y < 500; y++ {
		c := color.RGBA{R: uint8(y / 5), G: uint8(20 + y/3), B: uint8(40 + y*2/5), A: 255}
		for x := 0; x < 160; x++ {
			sky.SetRGBA(x, y, c)
		}
	}
	colours := map[color.RGBA]bool{}
	for y := 0; y < 500; y++ {
		colours[sky.RGBAAt(0, y)] = true
	}
	if len(colours) <= MaxColours {
		t.Fatalf("the test needs more than %d colours, has %d", MaxColours, len(colours))
	}
	second := copyOf(sky)
	rect(second, image.Rect(10, 10, 50, 30), color.RGBA{R: 250, G: 250, B: 10, A: 255})
	data := write(t, 12, []*image.RGBA{sky, second}, []image.Rectangle{{}, image.Rect(10, 10, 50, 30)})
	g, shown := decode(t, data)
	if len(g.Image) != 2 {
		t.Fatalf("%d frames", len(g.Image))
	}
	for _, f := range g.Image {
		if len(f.Palette) > 256 {
			t.Errorf("a palette of %d colours", len(f.Palette))
		}
	}
	// The reduced sky is close to the sky: no band is more than 3 levels away.
	worst := 0
	for y := 0; y < 500; y++ {
		a, b := sky.RGBAAt(5, y), shown[0].RGBAAt(5, y)
		for _, d := range []int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B)} {
			worst = max(worst, max(d, -d))
		}
	}
	if worst > 3 {
		t.Errorf("the reduced sky is up to %d levels from the original", worst)
	}
	// What did not change keeps the colour it was given before.
	for y := 0; y < 500; y++ {
		for x := 0; x < 160; x++ {
			if (image.Point{X: x, Y: y}).In(image.Rect(10, 10, 50, 30)) {
				continue
			}
			if shown[1].RGBAAt(x, y) != shown[0].RGBAAt(x, y) {
				t.Fatalf("pixel %d,%d changed with the second frame", x, y)
			}
		}
	}
	// The pixels that changed are exact: the frame has two colours.
	if got := shown[1].RGBAAt(20, 20); got != (color.RGBA{R: 250, G: 250, B: 10, A: 255}) {
		t.Errorf("the new pixels are %v", got)
	}
	if b := g.Image[1].Bounds(); b != image.Rect(10, 10, 50, 30) {
		t.Errorf("the second frame holds %v", b)
	}
}

func TestExactColoursUpTo255(t *testing.T) {
	// 255 different colours on one frame are all kept; a transparent entry is
	// added besides.
	img := image.NewRGBA(image.Rect(0, 0, 255, 8))
	for x := 0; x < 255; x++ {
		for y := 0; y < 8; y++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(x * 7), B: uint8(255 - x), A: 255})
		}
	}
	_, shown := decode(t, write(t, 12, []*image.RGBA{img}, []image.Rectangle{{}}))
	if !sameRGB(shown[0], img) {
		t.Error("255 colours were not kept exactly")
	}
	// 256 are reduced to 255.
	img.SetRGBA(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 1, G: 2, B: 4, A: 255})
	g, shown := decode(t, write(t, 12, []*image.RGBA{img}, []image.Rectangle{{}}))
	if sameRGB(shown[0], img) {
		t.Error("256 colours cannot be kept in a table with a transparent entry")
	}
	if len(g.Image[0].Palette) > 256 {
		t.Errorf("%d colours in the palette", len(g.Image[0].Palette))
	}
}

func TestReduceIsExactUpToTheLimitAndSteady(t *testing.T) {
	counts := map[colour]uint64{}
	rng := rand.New(rand.NewPCG(5, 6))
	for i := 0; i < 3000; i++ {
		counts[colour(rng.IntN(1<<24))] += uint64(1 + rng.IntN(50))
	}
	pal, index := reduce(counts, 255)
	if len(pal) != 255 {
		t.Fatalf("%d colours, want 255", len(pal))
	}
	if len(index) != len(counts) {
		t.Errorf("%d colours mapped of %d", len(index), len(counts))
	}
	for c, i := range index {
		if i < 0 || i >= len(pal) {
			t.Fatalf("colour %06x maps to %d", c, i)
		}
	}
	// Built again from a map filled in another order, the result is the same.
	for run := 0; run < 20; run++ {
		again := map[colour]uint64{}
		for c, n := range counts {
			again[c] = n
		}
		pal2, index2 := reduce(again, 255)
		for i := range pal {
			if pal[i] != pal2[i] {
				t.Fatalf("run %d: palette entry %d is %06x, was %06x", run, i, pal2[i], pal[i])
			}
		}
		for c, i := range index {
			if index2[c] != i {
				t.Fatalf("run %d: colour %06x maps to %d, was %d", run, c, index2[c], i)
			}
		}
	}
	// Fewer colours than the limit: each is its own entry.
	few := map[colour]uint64{0x000000: 5, 0xffffff: 1, 0x102030: 9, 0x102031: 2}
	pal, index = reduce(few, 255)
	if len(pal) != len(few) {
		t.Fatalf("%d entries for %d colours", len(pal), len(few))
	}
	for c, i := range index {
		if pal[i] != c {
			t.Errorf("colour %06x became %06x", c, pal[i])
		}
	}
	// One colour, and the weighted mean of a box.
	if pal, _ := reduce(map[colour]uint64{0x336699: 7}, 255); len(pal) != 1 || pal[0] != 0x336699 {
		t.Errorf("one colour gave %06x", pal)
	}
	pal, _ = reduce(map[colour]uint64{0x000000: 1, 0x0a0a0a: 3}, 1)
	if len(pal) != 1 || pal[0] != 0x080808 {
		t.Errorf("the mean of the two is %06x, want 080808", pal)
	}
}

func TestSplitsLargestErrorFirst(t *testing.T) {
	// Two far colours and two close: with three entries, the far ones are
	// kept apart and the close ones share one.
	counts := map[colour]uint64{0x000000: 10, 0xff0000: 10, 0x00ff00: 10, 0x00fe00: 10}
	pal, index := reduce(counts, 3)
	if len(pal) != 3 {
		t.Fatalf("%d colours", len(pal))
	}
	if index[0x00ff00] != index[0x00fe00] {
		t.Error("the two close colours were split")
	}
	if index[0x000000] == index[0xff0000] || index[0x000000] == index[0x00ff00] {
		t.Error("far colours share an entry")
	}
}

func TestAddChecksTheFrame(t *testing.T) {
	var buf bytes.Buffer
	w, err := NewWriter(&buf, 20, 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add(canvas(21, 10, color.RGBA{A: 255}), image.Rectangle{}); err == nil {
		t.Error("a frame of another size was accepted")
	}
	w, _ = NewWriter(&buf, 20, 10, 12)
	if err := w.Close(); err == nil {
		t.Error("a GIF with no frame was closed without error")
	}
	for _, c := range []struct{ w, h, fps int }{{0, 5, 12}, {5, 0, 12}, {70000, 5, 12}, {5, 5, 0}, {5, 5, 101}} {
		if _, err := NewWriter(io.Discard, c.w, c.h, c.fps); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
	// A frame added after Close is refused.
	w, _ = NewWriter(&buf, 4, 4, 12)
	img := canvas(4, 4, color.RGBA{A: 255})
	if err := w.Add(img, img.Rect); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Add(img, img.Rect); err == nil {
		t.Error("a frame was added after Close")
	}
	if err := w.Close(); err != nil {
		t.Errorf("a second Close gave %v", err)
	}
}

// failAfter is a writer that fails once n bytes have gone through.
type failAfter struct{ n int }

var errDisk = errors.New("disk full")

func (f *failAfter) Write(p []byte) (int, error) {
	if len(p) > f.n {
		n := f.n
		f.n = 0
		return n, errDisk
	}
	f.n -= len(p)
	return len(p), nil
}

func TestAWriteErrorIsKept(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	img := image.NewRGBA(image.Rect(0, 0, 300, 300))
	w, err := NewWriter(&failAfter{n: 20000}, 300, 300, 12)
	if err != nil {
		t.Fatal(err)
	}
	var got error
	for i := 0; i < 50 && got == nil; i++ {
		for k := 0; k < len(img.Pix); k += 4 {
			img.Pix[k], img.Pix[k+1], img.Pix[k+2], img.Pix[k+3] = uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)), 255
		}
		got = w.Add(img, img.Rect)
	}
	if !errors.Is(got, errDisk) {
		t.Fatalf("Add gave %v, want the write error", got)
	}
	if err := w.Close(); !errors.Is(err, errDisk) {
		t.Errorf("Close gave %v, want the write error", err)
	}
}

// counter counts what is written and keeps nothing.
type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

func heap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// TestMemoryDoesNotGrowWithTheLength adds frames that all differ, and checks
// that the bytes go out as they are made and that the memory in use after a
// thousand more frames is about what it was.
func TestMemoryDoesNotGrowWithTheLength(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	rng := rand.New(rand.NewPCG(2, 2))
	img := canvas(400, 240, color.RGBA{A: 255})
	out := &counter{}
	w, err := NewWriter(out, 400, 240, 12)
	if err != nil {
		t.Fatal(err)
	}
	add := func(n int) {
		for i := 0; i < n; i++ {
			x, y := rng.IntN(300), rng.IntN(180)
			r := image.Rect(x, y, x+60+rng.IntN(40), y+40+rng.IntN(20))
			for py := r.Min.Y; py < r.Max.Y; py++ {
				for px := r.Min.X; px < r.Max.X; px++ {
					img.SetRGBA(px, py, color.RGBA{R: uint8(rng.IntN(256)), G: uint8(rng.IntN(256)), B: uint8(rng.IntN(256)), A: 255})
				}
			}
			if err := w.Add(img, r); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(100)
	if out.n < 100000 {
		t.Errorf("only %d bytes written after 100 frames: the frames are kept", out.n)
	}
	before := heap()
	written := out.n
	add(1000)
	after := heap()
	if out.n < 5*written {
		t.Errorf("%d bytes after 1100 frames, %d after 100: the frames are kept", out.n, written)
	}
	if after > before+4<<20 {
		t.Errorf("the heap grew from %d to %d bytes over 1000 frames", before, after)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestNoiseSurvivesTheCompressor draws pixels that do not repeat, so that the
// table of the compressor fills and is cleared many times.
func TestNoiseSurvivesTheCompressor(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 8))
	img := image.NewRGBA(image.Rect(0, 0, 301, 257))
	for i := 0; i < len(img.Pix); i += 4 {
		c := palette40[rng.IntN(len(palette40))]
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	_, shown := decode(t, write(t, 12, []*image.RGBA{img}, []image.Rectangle{{}}))
	if !sameRGB(shown[0], img) {
		t.Error("the decoded picture is not the picture")
	}
}
