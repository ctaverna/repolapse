// Package plain prints a replay as text: one block per frame, then a
// summary. It is the format a program can check, and the only place that
// knows it.
//
// For every frame:
//
//	FRAME <n> COMMIT <i>/<total> <YYYY-MM-DD> <short-hash>
//	SCALE <files-per-floor>
//	BUILDING <name>\t<files>\t<floors>      (one per standing building)
//	AUTHOR <name>\t<commits>                (the ten busiest, most first)
//	<an empty line>
//
// and at the end:
//
//	SUMMARY
//	AUTHOR <name>\t<commits>                (every author, most first)
//	TOTAL files=<n> commits=<n>
//
// There are no escape sequences: names that come from the repository are
// cleaned (see skyline.Clean), so that a name cannot hold one, nor a tab or a
// line break that would break the format. The geometry is that of
// skyline.PlainLayout (120 by 40), which decides how tall buildings may be.
package plain

import (
	"bufio"
	"fmt"
	"io"

	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// BillboardSize is the number of authors printed in every frame.
const BillboardSize = 10

// Write replays the city for frames frames (counted from 1) and prints each
// of them, then the summary. The city must be new: Write calls Update itself.
func Write(w io.Writer, c *skyline.City, frames int) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	for f := 1; f <= frames; f++ {
		c.Update(f)
		cur := c.Current()
		if cur == nil {
			return fmt.Errorf("frame %d: no commit applied", f)
		}
		// Errors are sticky in a bufio.Writer: the first one is reported by
		// the final Flush.
		_, _ = fmt.Fprintf(bw, "FRAME %d COMMIT %d/%d %s %s\n", f, c.Applied(), c.Total(), cur.Date, cur.Short)
		_, _ = fmt.Fprintf(bw, "SCALE %s\n", skyline.FormatScale(c.Scale()))
		for _, b := range c.Standing() {
			_, _ = fmt.Fprintf(bw, "BUILDING %s\t%d\t%d\n", skyline.Clean(b.Name), b.Files, c.Floors(b))
		}
		for _, a := range c.Authors(BillboardSize) {
			_, _ = fmt.Fprintf(bw, "AUTHOR %s\t%d\n", skyline.Clean(a.Name), a.Commits)
		}
		_ = bw.WriteByte('\n')
	}
	_, _ = bw.WriteString("SUMMARY\n")
	for _, a := range c.Authors(0) {
		_, _ = fmt.Fprintf(bw, "AUTHOR %s\t%d\n", skyline.Clean(a.Name), a.Commits)
	}
	_, _ = fmt.Fprintf(bw, "TOTAL files=%d commits=%d\n", c.FileCount(), c.Total())
	return bw.Flush()
}
