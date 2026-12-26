package gif

import "slices"

// colour is a colour packed as 0xRRGGBB.
type colour uint32

func (c colour) channel(axis int) uint64 { return uint64(c>>(16-8*uint(axis))) & 0xff }

// weighted is a colour and the number of pixels that have it.
type weighted struct {
	c colour
	n uint64
}

// box is a set of colours that become one colour of the palette.
type box struct {
	v    []weighted
	err  uint64 // the sum of squared distances from the mean, on the axis
	axis int    // 0, 1 or 2 for red, green or blue: where the error is largest
}

func newBox(v []weighted) box {
	b := box{v: v}
	for axis := 0; axis < 3; axis++ {
		var n, s, q uint64
		for _, x := range v {
			f := x.c.channel(axis)
			n += x.n
			s += x.n * f
			q += x.n * f * f
		}
		if n == 0 {
			continue
		}
		// q - s²/n, with whole numbers: s²/n never exceeds q.
		if e := q - s*s/n; e > b.err {
			b.err, b.axis = e, axis
		}
	}
	return b
}

// reduce chooses at most limit colours for the pixels counted in counts, and
// says which of them each colour of counts becomes. It starts from one box
// with all the colours and splits the box with the largest error, along the
// axis where its error is largest, at the mean of that axis, until there are
// limit boxes or no box has an error left. Each box becomes its weighted mean.
//
// The colours are sorted before anything else and every tie is broken by
// position or by colour, so that the result does not depend on the order in
// which a map gives its keys.
func reduce(counts map[colour]uint64, limit int) (palette []colour, index map[colour]int) {
	all := make([]weighted, 0, len(counts))
	for c, n := range counts {
		all = append(all, weighted{c, n})
	}
	slices.SortFunc(all, func(a, b weighted) int { return int(a.c) - int(b.c) })

	boxes := []box{newBox(all)}
	for len(boxes) < limit {
		w := 0
		for i := range boxes {
			if boxes[i].err > boxes[w].err {
				w = i
			}
		}
		b := boxes[w]
		if b.err == 0 {
			break
		}
		axis := b.axis
		slices.SortFunc(b.v, func(x, y weighted) int {
			if d := int(x.c.channel(axis)) - int(y.c.channel(axis)); d != 0 {
				return d
			}
			return int(x.c) - int(y.c)
		})
		var n, s uint64
		for _, x := range b.v {
			n += x.n
			s += x.n * x.c.channel(axis)
		}
		mean := s / n
		m, _ := slices.BinarySearchFunc(b.v, mean, func(x weighted, mean uint64) int {
			if x.c.channel(axis) > mean {
				return 1
			}
			return -1
		})
		// A box with an error has colours on both sides of its mean; keep
		// the split inside the box all the same.
		m = min(max(m, 1), len(b.v)-1)
		boxes[w] = newBox(b.v[:m:m])
		boxes = append(boxes, newBox(b.v[m:]))
	}

	palette = make([]colour, len(boxes))
	index = make(map[colour]int, len(all))
	for i, b := range boxes {
		var n, r, g, bl uint64
		for _, x := range b.v {
			n += x.n
			r += x.n * x.c.channel(0)
			g += x.n * x.c.channel(1)
			bl += x.n * x.c.channel(2)
			index[x.c] = i
		}
		palette[i] = colour((r+n/2)/n<<16 | (g+n/2)/n<<8 | (bl+n/2)/n)
	}
	return palette, index
}
