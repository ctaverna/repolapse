package replay

import (
	"strconv"

	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// Summary is the line that says what a replay showed: it is printed when the
// terminal replay ends, and read out by the web player.
func Summary(name string, c *skyline.City) string {
	return skyline.Clean(name) + ": " + groupDigits(c.Total()) + " commits, " + groupDigits(len(c.Authors(0))) +
		" authors, " + groupDigits(c.FileCount()) + " files in " + strconv.Itoa(len(c.Standing())) + " buildings."
}

// groupDigits writes a number with commas between the thousands.
func groupDigits(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
