// Package gif writes an animated GIF one frame at a time.
//
// The standard library can only encode an animation that is whole in memory,
// which for a replay of a minute is hundreds of megabytes. This package writes
// the container itself, with the data of compress/lzw, and keeps one frame: a
// frame is written when the next one that differs arrives and its delay is
// known.
//
// A frame holds only the rectangle that changed, and the pixels in it that did
// not change are transparent. A frame equal to the one before it makes that
// one last longer.
package gif

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
)

// MaxColours is how many colours a frame can have besides the transparent one.
const MaxColours = 255

// maxDelay is the longest delay of a frame, in hundredths of a second.
const maxDelay = 1<<16 - 1

// Writer writes a GIF. It is not safe for concurrent use.
type Writer struct {
	out    *bufio.Writer
	w, h   int
	fps    int
	n      int    // frames added, equal ones too
	prev   []byte // the last frame, as given
	stride int
	pend   *frame // the frame not written yet
	err    error
	closed bool
}

// frame is a frame ready to be written, but for its delay.
type frame struct {
	rect        image.Rectangle
	palette     []byte // 3 bytes a colour, a power of two colours
	tableBits   int    // the colour table has 2^tableBits entries
	transparent bool
	delay       int
	data        []byte // the image data: code size and blocks
}

// NewWriter starts a GIF of width by height pixels that loops for ever, with
// frames at fps frames a second. The header is written at once. The output is
// not closed by Close.
func NewWriter(out io.Writer, width, height, fps int) (*Writer, error) {
	if width < 1 || height < 1 || width > 0xffff || height > 0xffff {
		return nil, fmt.Errorf("gif: a size of %dx%d cannot be written", width, height)
	}
	if fps < 1 || fps > 100 {
		return nil, fmt.Errorf("gif: %d frames a second cannot be written (1 to 100)", fps)
	}
	w := &Writer{out: bufio.NewWriterSize(out, 64<<10), w: width, h: height, fps: fps}
	w.write([]byte("GIF89a"))
	// Screen: size, no global colour table, 8 bits a colour, background 0.
	w.write(binary.LittleEndian.AppendUint16(nil, uint16(width)))
	w.write(binary.LittleEndian.AppendUint16(nil, uint16(height)))
	w.write([]byte{0x70, 0, 0})
	// The loop extension: for ever.
	w.write([]byte{0x21, 0xff, 0x0b})
	w.write([]byte("NETSCAPE2.0"))
	w.write([]byte{0x03, 0x01, 0x00, 0x00, 0x00})
	return w, w.err
}

func (w *Writer) write(p []byte) {
	if w.err == nil {
		_, w.err = w.out.Write(p)
	}
}

// delay is the delay of frame number n (from 1), in hundredths of a second:
// round(100·n/fps) - round(100·(n-1)/fps). The error of the rounding does
// not add up: the total after n frames is round(100·n/fps).
func (w *Writer) delay(n int) int {
	at := func(n int) int { return (200*n + w.fps) / (2 * w.fps) }
	return at(n) - at(n-1)
}

// Add adds the next frame of the video. img is the whole picture, of the size
// of the GIF. changed is a rectangle that covers every pixel that is not as it
// was in the frame added before; it is ignored for the first frame, which is
// written whole. img is read now and may change after.
func (w *Writer) Add(img *image.RGBA, changed image.Rectangle) error {
	if w.err != nil {
		return w.err
	}
	if w.closed {
		return errors.New("gif: the writer is closed")
	}
	if img.Rect != image.Rect(0, 0, w.w, w.h) || (w.prev != nil && img.Stride != w.stride) {
		return fmt.Errorf("gif: a frame of %v in a GIF of %dx%d", img.Rect.Size(), w.w, w.h)
	}
	w.n++
	d := w.delay(w.n)

	first := w.prev == nil
	area := img.Rect
	if !first {
		area = changed.Intersect(img.Rect)
	}
	box := w.diff(img, area, first)
	if box.Empty() {
		w.extend(d)
		return w.err
	}
	f := w.encode(img, box, first)
	f.delay = d
	w.push(f)
	w.remember(img, box)
	return w.err
}

// diff gives the smallest rectangle, within area, that holds every pixel that
// differs from the frame before.
func (w *Writer) diff(img *image.RGBA, area image.Rectangle, first bool) image.Rectangle {
	if first {
		return area
	}
	var box image.Rectangle
	for y := area.Min.Y; y < area.Max.Y; y++ {
		a := img.Pix[y*img.Stride+4*area.Min.X : y*img.Stride+4*area.Max.X]
		b := w.prev[y*w.stride+4*area.Min.X : y*w.stride+4*area.Max.X]
		if bytes.Equal(a, b) {
			continue
		}
		lo := 0
		for lo < len(a) && rgbEqual(a[lo:], b[lo:]) {
			lo += 4
		}
		if lo == len(a) { // only the alpha differs
			continue
		}
		hi := len(a) - 4
		for rgbEqual(a[hi:], b[hi:]) {
			hi -= 4
		}
		box = box.Union(image.Rect(area.Min.X+lo/4, y, area.Min.X+hi/4+1, y+1))
	}
	return box
}

func rgbEqual(a, b []byte) bool { return a[0] == b[0] && a[1] == b[1] && a[2] == b[2] }

// remember keeps the part of the picture that was written.
func (w *Writer) remember(img *image.RGBA, box image.Rectangle) {
	if w.prev == nil {
		w.stride = img.Stride
		w.prev = make([]byte, len(img.Pix))
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		from, to := y*img.Stride+4*box.Min.X, y*img.Stride+4*box.Max.X
		copy(w.prev[from:to], img.Pix[from:to])
	}
}

// encode makes the frame of the pixels of img in box that differ from the
// frame before: the others are transparent. With more than 255 colours they
// are reduced to 255 for this frame.
func (w *Writer) encode(img *image.RGBA, box image.Rectangle, first bool) *frame {
	changed := func(x, y int) (colour, bool) {
		o := y*img.Stride + 4*x
		p := img.Pix[o : o+3 : o+3]
		if !first && rgbEqual(p, w.prev[y*w.stride+4*x:]) {
			return 0, false
		}
		return colour(p[0])<<16 | colour(p[1])<<8 | colour(p[2]), true
	}

	counts := map[colour]uint64{}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if c, ok := changed(x, y); ok {
				counts[c]++
			}
		}
	}
	palette, index := reduce(counts, MaxColours)

	pixels := make([]byte, box.Dx()*box.Dy())
	transparent := false
	i := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if c, ok := changed(x, y); ok {
				pixels[i] = byte(index[c] + 1)
			} else {
				transparent = true
			}
			i++
		}
	}

	// The entry 0 of the table is the transparent colour.
	entries := make([]byte, 0, 3*(len(palette)+1))
	entries = append(entries, 0, 0, 0)
	for _, c := range palette {
		entries = append(entries, byte(c>>16), byte(c>>8), byte(c))
	}
	return w.frameOf(box, entries, pixels, transparent)
}

// frameOf compresses the indices of the pixels and pads the table of colours
// to a power of two.
func (w *Writer) frameOf(box image.Rectangle, entries, pixels []byte, transparent bool) *frame {
	bits := 1
	for 1<<bits < len(entries)/3 {
		bits++
	}
	for len(entries) < 3<<bits {
		entries = append(entries, 0)
	}
	f := &frame{rect: box, palette: entries, tableBits: bits, transparent: transparent}
	litWidth := max(bits, 2)
	var buf bytes.Buffer
	buf.WriteByte(byte(litWidth))
	blocks := &blockWriter{out: &buf}
	z := lzw.NewWriter(blocks, lzw.LSB, litWidth)
	// A bytes.Buffer does not fail, and neither does the compressor on it.
	_, _ = z.Write(pixels)
	_ = z.Close()
	blocks.close()
	f.data = buf.Bytes()
	return f
}

// extend makes the frame that is waiting last d hundredths of a second more.
// When it would pass the longest delay a frame can have, it is written and the
// time goes to a frame of one transparent pixel.
func (w *Writer) extend(d int) {
	if w.pend == nil {
		return
	}
	if w.pend.delay+d <= maxDelay {
		w.pend.delay += d
		return
	}
	f := w.frameOf(image.Rect(0, 0, 1, 1), make([]byte, 6), []byte{0}, true)
	f.delay = d
	w.push(f)
}

// push writes the frame that was waiting and keeps f in its place.
func (w *Writer) push(f *frame) {
	w.flush()
	w.pend = f
}

// flush writes the frame that is waiting.
func (w *Writer) flush() {
	f := w.pend
	if f == nil || w.err != nil {
		return
	}
	w.pend = nil
	// Graphic control: leave the frame in place, the delay, the transparent colour.
	packed := byte(1 << 2)
	if f.transparent {
		packed |= 1
	}
	w.write([]byte{0x21, 0xf9, 0x04, packed})
	w.write(binary.LittleEndian.AppendUint16(nil, uint16(f.delay)))
	w.write([]byte{0, 0})
	// Image: place, size, a local table of colours.
	w.write([]byte{0x2c})
	for _, v := range []int{f.rect.Min.X, f.rect.Min.Y, f.rect.Dx(), f.rect.Dy()} {
		w.write(binary.LittleEndian.AppendUint16(nil, uint16(v)))
	}
	w.write([]byte{0x80 | byte(f.tableBits-1)})
	w.write(f.palette)
	w.write(f.data)
}

// Close writes the frame that is waiting and the end of the file. It does not
// close the output. A GIF with no frame is an error.
func (w *Writer) Close() error {
	if w.closed {
		return w.err
	}
	w.closed = true
	if w.err == nil && w.n == 0 {
		w.err = errors.New("gif: no frame was added")
	}
	w.flush()
	w.write([]byte{0x3b})
	if w.err == nil {
		w.err = w.out.Flush()
	}
	return w.err
}

// blockWriter cuts what is written in blocks of at most 255 bytes, each with
// its length before it, as GIF data is.
type blockWriter struct {
	out *bytes.Buffer
	buf [255]byte
	n   int
}

func (b *blockWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		c := copy(b.buf[b.n:], p)
		b.n += c
		p = p[c:]
		if b.n == len(b.buf) {
			b.emit()
		}
	}
	return total, nil
}

func (b *blockWriter) emit() {
	if b.n > 0 {
		b.out.WriteByte(byte(b.n))
		b.out.Write(b.buf[:b.n])
		b.n = 0
	}
}

// close writes what is left and the empty block that ends the data.
func (b *blockWriter) close() {
	b.emit()
	b.out.WriteByte(0)
}
