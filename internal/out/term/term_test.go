package term

import (
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
)

var (
	red   = cell.RGB{R: 200, G: 0, B: 0}
	navy  = cell.RGB{R: 0, G: 0, B: 80}
	white = cell.RGB{R: 255, G: 255, B: 255}
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name     string
		env      map[string]string
		terminal bool
		want     ColorMode
	}{
		{"not a terminal", map[string]string{"COLORTERM": "truecolor"}, false, None},
		{"NO_COLOR", map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, true, None},
		{"empty NO_COLOR does not count", map[string]string{"NO_COLOR": "", "COLORTERM": "truecolor"}, true, TrueColor},
		{"dumb", map[string]string{"TERM": "dumb"}, true, None},
		{"truecolor", map[string]string{"COLORTERM": "truecolor", "TERM": "xterm"}, true, TrueColor},
		{"24bit", map[string]string{"COLORTERM": "24bit"}, true, TrueColor},
		{"Windows Terminal", map[string]string{"WT_SESSION": "abc"}, true, TrueColor},
		{"256 colours", map[string]string{"TERM": "xterm-256color"}, true, ANSI256},
		{"Apple Terminal", map[string]string{"TERM": "xterm", "TERM_PROGRAM": "Apple_Terminal"}, true, ANSI256},
		{"plain xterm", map[string]string{"TERM": "xterm"}, true, ANSI16},
		{"nothing known", map[string]string{}, true, ANSI16},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Detect(envOf(c.env), c.terminal); got != c.want {
				t.Errorf("Detect = %v, want %v", got, c.want)
			}
		})
	}
}

func TestParseMode(t *testing.T) {
	env := envOf(map[string]string{"COLORTERM": "truecolor"})
	cases := []struct {
		in       string
		terminal bool
		want     ColorMode
	}{
		{"", true, TrueColor}, {"auto", true, TrueColor}, {"auto", false, None},
		{"truecolor", false, TrueColor}, {"24bit", true, TrueColor},
		{"256", true, ANSI256}, {"16", true, ANSI16}, {"none", true, None}, {"NONE", true, None},
	}
	for _, c := range cases {
		got, err := ParseMode(c.in, env, c.terminal)
		if err != nil || got != c.want {
			t.Errorf("ParseMode(%q, %v) = %v, %v; want %v", c.in, c.terminal, got, err, c.want)
		}
	}
	if _, err := ParseMode("rainbow", env, true); err == nil || !strings.Contains(err.Error(), "rainbow") {
		t.Errorf("an unknown mode should be an error that names it, got %v", err)
	}
}

func TestTo256(t *testing.T) {
	cases := []struct {
		c    cell.RGB
		want int
	}{
		{cell.RGB{}, 16},
		{white, 231},
		{cell.RGB{R: 255}, 196},
		{cell.RGB{G: 255}, 46},
		{cell.RGB{B: 255}, 21},
		{cell.RGB{R: 95, G: 135, B: 175}, 67},
		{cell.RGB{R: 128, G: 128, B: 128}, 244},
		{cell.RGB{R: 8, G: 8, B: 8}, 232},
		{cell.RGB{R: 238, G: 238, B: 238}, 255},
	}
	for _, c := range cases {
		if got := To256(c.c); got != c.want {
			t.Errorf("To256(%+v) = %d, want %d", c.c, got, c.want)
		}
	}
	// Every answer is a valid palette entry.
	for r := 0; r < 256; r += 17 {
		for g := 0; g < 256; g += 17 {
			for b := 0; b < 256; b += 17 {
				if n := To256(cell.RGB{R: uint8(r), G: uint8(g), B: uint8(b)}); n < 16 || n > 255 {
					t.Fatalf("To256(%d,%d,%d) = %d", r, g, b, n)
				}
			}
		}
	}
}

func TestTo16(t *testing.T) {
	cases := []struct {
		c    cell.RGB
		want int
	}{
		{cell.RGB{}, 0},
		{cell.RGB{R: 255}, 9},
		{cell.RGB{R: 200}, 1},
		{cell.RGB{G: 255}, 10},
		{white, 15},
		{cell.RGB{R: 240, G: 240, B: 240}, 7},
		{cell.RGB{R: 20, G: 20, B: 30}, 0},
	}
	for _, c := range cases {
		if got := To16(c.c); got != c.want {
			t.Errorf("To16(%+v) = %d, want %d", c.c, got, c.want)
		}
	}
}

func TestEncodeTrueColor(t *testing.T) {
	g := cell.NewGrid(3, 2)
	g.Text(0, 0, "ab", red, &navy)
	g.Text(0, 1, "c", white, nil)
	got := Encode(g, TrueColor)
	want := "\x1b[0;38;2;200;0;0;48;2;0;0;80mab" + // one sequence for the run of two
		"\x1b[0;38;2;255;255;255;48;2;0;0;0m " + // a blank, with the default colours
		"\r\n" +
		"\x1b[0;38;2;255;255;255;48;2;0;0;0mc  " + // the style starts again on a new row
		"\x1b[0m"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestEncodeNoColor(t *testing.T) {
	g := cell.NewGrid(3, 2)
	g.Text(0, 0, "ab", red, &navy)
	g.Text(0, 1, "c", white, nil)
	got := Encode(g, None)
	if got != "ab \r\nc  " {
		t.Errorf("got %q", got)
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("no escape sequences expected")
	}
}

func TestEncodeNoTrailingLineBreak(t *testing.T) {
	g := cell.NewGrid(2, 3)
	for _, m := range []ColorMode{None, ANSI16, ANSI256, TrueColor} {
		out := Encode(g, m)
		if strings.HasSuffix(strings.TrimSuffix(out, "\x1b[0m"), "\n") {
			t.Errorf("%v: a line break after the last row: %q", m, out)
		}
		if n := strings.Count(out, "\r\n"); n != 2 {
			t.Errorf("%v: %d line breaks, want 2", m, n)
		}
	}
}

func TestEncodeResetsAtTheEnd(t *testing.T) {
	g := cell.NewGrid(2, 1)
	for _, m := range []ColorMode{ANSI16, ANSI256, TrueColor} {
		if out := Encode(g, m); !strings.HasSuffix(out, "\x1b[0m") {
			t.Errorf("%v: should end with a reset: %q", m, out)
		}
	}
	if out := Encode(g, None); strings.Contains(out, "\x1b") {
		t.Errorf("none: should have no sequences")
	}
}

func TestEncodeRunsAreMerged(t *testing.T) {
	g := cell.NewGrid(20, 1)
	g.Text(0, 0, "aaaaaaaaaaaaaaaaaaaa", red, &navy)
	if n := strings.Count(Encode(g, TrueColor), "\x1b[0;"); n != 1 {
		t.Errorf("%d style sequences for one run", n)
	}
	g.Text(5, 0, "b", white, &navy)
	if n := strings.Count(Encode(g, TrueColor), "\x1b[0;"); n != 3 {
		t.Errorf("%d style sequences, want 3 (run, change, run)", n)
	}
}

func TestEncode256And16(t *testing.T) {
	g := cell.NewGrid(1, 1)
	g.Put(0, 0, 'x', cell.RGB{R: 255}, &cell.RGB{B: 255})
	if got, want := Encode(g, ANSI256), "\x1b[0;38;5;196;48;5;21mx\x1b[0m"; got != want {
		t.Errorf("256: got %q, want %q", got, want)
	}
	// 16 colours: bright red text (91) on blue (44: 0,0,238 is the nearest to 0,0,255).
	if got, want := Encode(g, ANSI16), "\x1b[0;91;44mx\x1b[0m"; got != want {
		t.Errorf("16: got %q, want %q", got, want)
	}
	g.Put(0, 0, 'x', cell.RGB{R: 205}, &cell.RGB{})
	if got, want := Encode(g, ANSI16), "\x1b[0;31;40mx\x1b[0m"; got != want {
		t.Errorf("16 normal colours: got %q, want %q", got, want)
	}
}

func TestEncodeWideRune(t *testing.T) {
	g := cell.NewGrid(4, 1)
	g.Text(0, 0, "a世b", red, nil)
	got := Encode(g, None)
	if got != "a世b" { // 4 columns: a, the wide rune (2), b
		t.Errorf("got %q", got)
	}
	if n := strings.Count(got, "世"); n != 1 {
		t.Errorf("the wide rune appears %d times", n)
	}
}

func TestEncodeEmptyGrid(t *testing.T) {
	for _, m := range []ColorMode{None, TrueColor} {
		if out := Encode(cell.NewGrid(0, 0), m); out != "" {
			t.Errorf("%v: an empty grid encodes to %q", m, out)
		}
	}
}

func BenchmarkEncode120x40(b *testing.B) {
	g := cell.NewGrid(120, 40)
	for y := 0; y < 40; y++ {
		for x := 0; x < 120; x++ {
			bg := cell.RGB{R: uint8(x), G: uint8(y * 6), B: uint8(x + y)}
			g.Put(x, y, '▄', cell.RGB{R: uint8(y), G: 200, B: uint8(x)}, &bg)
		}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Encode(g, TrueColor)
	}
}
