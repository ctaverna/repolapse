package skyline

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/ctaverna/repolapse/internal/cell"
)

// Clean turns anything that cannot be printed into a space: control
// characters (escape, bell, tab, line breaks), and the invisible characters
// that change the direction of text. Names, subjects and paths come from the
// repository, which can be someone else's: whatever the program writes to a
// terminal from them goes through here, so that a repository cannot send
// commands to the terminal of whoever replays it.
func Clean(s string) string {
	return clean(s)
}

// Fit cuts a string to a width in columns, with an ellipsis when it is cut.
func Fit(s string, width int) string { return fit(s, width) }

// Group writes a number with commas between the thousands.
func Group(n int) string { return group(n) }

// clean is Clean.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
}

// fit shortens s to at most width columns, ending in an ellipsis when it had
// to cut.
func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if cell.StringWidth(s) <= width {
		return s
	}
	var out []rune
	w := 0
	for _, r := range s {
		cw := cell.Width(r)
		if w+cw > width-1 {
			break
		}
		out = append(out, r)
		w += cw
	}
	return string(out) + "…"
}

// trim shortens a building name to w columns, keeping a trailing "+" (the
// mark of a building that groups several directories).
func trim(s string, w int) string {
	if cell.StringWidth(s) <= w {
		return s
	}
	if strings.HasSuffix(s, "+") && w >= 4 {
		return trim(strings.TrimSuffix(s, "+"), w-1) + "+"
	}
	var out []rune
	n := 0
	for _, r := range s {
		cw := cell.Width(r)
		if n+cw > w {
			break
		}
		out = append(out, r)
		n += cw
	}
	return string(out)
}

// group writes a number with commas between the thousands: 12795 is "12,795".
func group(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
