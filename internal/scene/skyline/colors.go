package skyline

import (
	"hash/crc32"
	"sort"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
)

// palette holds the colours of the busiest authors: as distinct from one
// another as possible.
var palette = []cell.RGB{
	{R: 255, G: 196, B: 54}, {R: 64, G: 190, B: 255}, {R: 255, G: 92, B: 92},
	{R: 110, G: 230, B: 120}, {R: 205, G: 130, B: 255}, {R: 255, G: 150, B: 60},
	{R: 60, G: 225, B: 205}, {R: 255, G: 135, B: 200}, {R: 180, G: 205, B: 255},
	{R: 210, G: 250, B: 110}, {R: 255, G: 220, B: 160}, {R: 150, G: 150, B: 255},
	{R: 255, G: 110, B: 150}, {R: 140, G: 210, B: 160},
}

// unknownAuthor is the colour of an author the city has never heard of.
var unknownAuthor = cell.RGB{R: 230, G: 230, B: 230}

// authorColors gives each author a stable colour: the busiest authors, over
// the whole replay, get the palette in order; the others get a hue taken
// from their name.
func authorColors(commits []history.Commit) map[string]cell.RGB {
	totals := make(map[string]int)
	for i := range commits {
		totals[commits[i].Author]++
	}
	ranked := make([]string, 0, len(totals))
	for a := range totals {
		ranked = append(ranked, a)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if totals[ranked[i]] != totals[ranked[j]] {
			return totals[ranked[i]] > totals[ranked[j]]
		}
		return ranked[i] < ranked[j]
	})
	colors := make(map[string]cell.RGB, len(ranked))
	for i, a := range ranked {
		if i < len(palette) {
			colors[a] = palette[i]
			continue
		}
		hue := float64(crc32.ChecksumIEEE([]byte(a))%1000) / 1000
		colors[a] = hsv(hue, 0.5, 0.97)
	}
	return colors
}

// AuthorColors is the colour of each author of a history, as the city gives
// them, for the other scenes to use the same ones.
func AuthorColors(commits []history.Commit) map[string]cell.RGB { return authorColors(commits) }

// UnknownAuthor is the colour of an author not in the history.
func UnknownAuthor() cell.RGB { return unknownAuthor }

// Color is the colour of an author.
func (c *City) Color(author string) cell.RGB {
	if col, ok := c.colors[author]; ok {
		return col
	}
	return unknownAuthor
}

// hsv converts hue, saturation and value, each in 0..1, to a colour.
func hsv(h, s, v float64) cell.RGB {
	i := int(h*6) % 6
	f := h*6 - float64(int(h*6))
	p, q, t := v*(1-s), v*(1-f*s), v*(1-(1-f)*s)
	var r, g, b float64
	switch i {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return cell.RGB{R: uint8(r * 255), G: uint8(g * 255), B: uint8(b * 255)}
}

// districtColors are the body colours of the districts a source tree usually
// has; any other district gets a muted colour from its name.
var districtColors = map[string]cell.RGB{
	"doc":     {R: 128, G: 104, B: 86},
	"misc":    {R: 96, G: 112, B: 96},
	"src":     {R: 112, G: 90, B: 124},
	"src/cmd": {R: 74, G: 92, B: 132},
	"src/pkg": {R: 92, G: 104, B: 122},
	"test":    {R: 124, G: 92, B: 78},
	"suburbs": {R: 112, G: 108, B: 92},
}

func districtColor(d string) cell.RGB {
	if c, ok := districtColors[d]; ok {
		return c
	}
	return hsv(float64(crc32.ChecksumIEEE([]byte(d))%1000)/1000, 0.22, 0.48)
}
