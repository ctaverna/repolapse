// Package term turns a cell grid into the text a terminal draws.
package term

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ctaverna/repolapse/internal/cell"
)

// ColorMode says how many colours the terminal can show.
type ColorMode uint8

const (
	// None: runes only, no escape sequences.
	None ColorMode = iota
	// ANSI16: the 16 standard colours.
	ANSI16
	// ANSI256: the 256-colour palette.
	ANSI256
	// TrueColor: 24-bit colour.
	TrueColor
)

func (m ColorMode) String() string {
	switch m {
	case ANSI16:
		return "16"
	case ANSI256:
		return "256"
	case TrueColor:
		return "truecolor"
	default:
		return "none"
	}
}

// ParseMode reads a --color value: auto, truecolor, 256, 16 or none. For
// "auto" it returns Detect's answer for the given environment.
func ParseMode(s string, env func(string) string, isTerminal bool) (ColorMode, error) {
	switch strings.ToLower(s) {
	case "", "auto":
		return Detect(env, isTerminal), nil
	case "truecolor", "24bit", "true":
		return TrueColor, nil
	case "256":
		return ANSI256, nil
	case "16":
		return ANSI16, nil
	case "none", "off", "no":
		return None, nil
	}
	return None, fmt.Errorf("unknown colour mode %q (want auto, truecolor, 256, 16 or none)", s)
}

// Detect picks the best colour mode the terminal supports. Output that is not
// a terminal gets none, and so does a set NO_COLOR (see no-color.org: an
// empty value does not count).
func Detect(env func(string) string, isTerminal bool) ColorMode {
	if !isTerminal || env("NO_COLOR") != "" {
		return None
	}
	term := env("TERM")
	if term == "dumb" {
		return None
	}
	colorterm := strings.ToLower(env("COLORTERM"))
	switch {
	case strings.Contains(colorterm, "truecolor"), strings.Contains(colorterm, "24bit"),
		env("WT_SESSION") != "":
		return TrueColor
	case strings.Contains(term, "256color"), env("TERM_PROGRAM") == "Apple_Terminal":
		return ANSI256
	}
	return ANSI16
}

const reset = "\x1b[0m"

// Encode draws a grid as text, starting from the top-left corner. Rows are
// separated by "\r\n", with none after the last. Colours are written once
// per run of cells with the same colours, and again at the start of every
// row. Unless the mode is None, the text ends by resetting the colours.
func Encode(g *cell.Grid, mode ColorMode) string {
	var sb strings.Builder
	sb.Grow(g.W*g.H + g.H*32)
	buf := make([]byte, 0, 64)
	for y := 0; y < g.H; y++ {
		var last [2]cell.RGB
		have := false
		for x := 0; x < g.W; x++ {
			c := &g.Cells[y*g.W+x]
			if c.Rune == 0 { // the second half of a wide rune
				continue
			}
			if mode != None {
				cur := [2]cell.RGB{c.FG, c.BG}
				if !have || last != cur {
					buf = appendStyle(buf[:0], c.FG, c.BG, mode)
					sb.Write(buf)
					last, have = cur, true
				}
			}
			sb.WriteRune(c.Rune)
		}
		if y < g.H-1 {
			sb.WriteString("\r\n")
		}
	}
	if mode != None && g.H > 0 {
		sb.WriteString(reset)
	}
	return sb.String()
}

// appendStyle appends the sequence that sets a foreground and a background.
func appendStyle(b []byte, fg, bg cell.RGB, mode ColorMode) []byte {
	b = append(b, "\x1b[0;"...)
	switch mode {
	case TrueColor:
		b = append(b, "38;2;"...)
		b = appendRGB(b, fg)
		b = append(b, ";48;2;"...)
		b = appendRGB(b, bg)
	case ANSI256:
		b = append(b, "38;5;"...)
		b = strconv.AppendInt(b, int64(To256(fg)), 10)
		b = append(b, ";48;5;"...)
		b = strconv.AppendInt(b, int64(To256(bg)), 10)
	default: // ANSI16
		f, k := To16(fg), To16(bg)
		b = strconv.AppendInt(b, int64(sgr16(f, 30)), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(sgr16(k, 40)), 10)
	}
	return append(b, 'm')
}

func appendRGB(b []byte, c cell.RGB) []byte {
	b = strconv.AppendInt(b, int64(c.R), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(c.G), 10)
	b = append(b, ';')
	return strconv.AppendInt(b, int64(c.B), 10)
}

// sgr16 is the code for colour i of the 16 standard ones, given the code of
// colour 0 (30 for text, 40 for background). The bright ones start 60 higher.
func sgr16(i, base int) int {
	if i < 8 {
		return base + i
	}
	return base + 60 + i - 8
}

// cubeLevels are the six levels of each channel in the 256-colour cube.
var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// To256 returns the colour of the 256-colour palette that is closest to c:
// the nearest of the 6×6×6 cube (16 to 231) and of the 24 greys (232 to 255).
func To256(c cell.RGB) int {
	r, g, b := nearestLevel(int(c.R)), nearestLevel(int(c.G)), nearestLevel(int(c.B))
	cube := 16 + 36*r + 6*g + b
	cubeDist := dist(c, cell.RGB{R: uint8(cubeLevels[r]), G: uint8(cubeLevels[g]), B: uint8(cubeLevels[b])})

	avg := (int(c.R) + int(c.G) + int(c.B)) / 3
	gi := min(23, max(0, (avg-8+5)/10))
	gv := uint8(8 + 10*gi)
	if grey := dist(c, cell.RGB{R: gv, G: gv, B: gv}); grey < cubeDist {
		return 232 + gi
	}
	return cube
}

func nearestLevel(v int) int {
	best, bestD := 0, 1<<30
	for i, l := range cubeLevels {
		if d := (v - l) * (v - l); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// ansi16 are the 16 standard colours, as most terminals draw them.
var ansi16 = [16]cell.RGB{
	rgb(0, 0, 0), rgb(205, 0, 0), rgb(0, 205, 0), rgb(205, 205, 0),
	rgb(0, 0, 238), rgb(205, 0, 205), rgb(0, 205, 205), rgb(229, 229, 229),
	rgb(127, 127, 127), rgb(255, 0, 0), rgb(0, 255, 0), rgb(255, 255, 0),
	rgb(92, 92, 255), rgb(255, 0, 255), rgb(0, 255, 255), rgb(255, 255, 255),
}

func rgb(r, g, b uint8) cell.RGB { return cell.RGB{R: r, G: g, B: b} }

// To16 returns the standard colour (0 to 15) closest to c. Ties go to the
// lower number.
func To16(c cell.RGB) int {
	best, bestD := 0, 1<<30
	for i, p := range ansi16 {
		if d := dist(c, p); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// dist is the squared distance between two colours in RGB.
func dist(a, b cell.RGB) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return dr*dr + dg*dg + db*db
}
