package plain

import (
	"bufio"
	"fmt"
	"io"
	"math"

	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/scene/territory"
)

// WriteMap is Write for the treemap and petri styles. For every frame:
//
//	FRAME <n> COMMIT <i>/<total> <YYYY-MM-DD> <short-hash>
//	TILE <scale>                                (WxH, 1/N, or pixels per site in a petri dish)
//	TERRITORY <name>\t<files>\t<vitality 0-100> (one per territory with files)
//	AUTHOR <name>\t<commits>                    (the ten busiest, most first)
//	<an empty line>
//
// and at the end the same summary as the city's. The geometry is that of the
// city's plain output, 120 by 40. The map must be new: WriteMap calls Update
// itself.
func WriteMap(w io.Writer, m *territory.Map, frames int) error {
	m.SetSize(skyline.PlainLayout.W, skyline.PlainLayout.H)
	bw := bufio.NewWriterSize(w, 1<<16)
	for f := 1; f <= frames; f++ {
		m.Update(f)
		cur := m.Current()
		if cur == nil {
			return fmt.Errorf("frame %d: no commit applied", f)
		}
		_, _ = fmt.Fprintf(bw, "FRAME %d COMMIT %d/%d %s %s\n", f, m.Applied(), m.Total(), cur.Date, cur.Short)
		_, _ = fmt.Fprintf(bw, "TILE %s\n", m.Scale())
		for _, t := range m.Territories() {
			_, _ = fmt.Fprintf(bw, "TERRITORY %s\t%d\t%d\n", skyline.Clean(t.Name), t.Files, int(math.Round(100*t.Vitality)))
		}
		for _, a := range m.Authors(BillboardSize) {
			_, _ = fmt.Fprintf(bw, "AUTHOR %s\t%d\n", skyline.Clean(a.Name), a.Commits)
		}
		_ = bw.WriteByte('\n')
	}
	_, _ = bw.WriteString("SUMMARY\n")
	for _, a := range m.Authors(0) {
		_, _ = fmt.Fprintf(bw, "AUTHOR %s\t%d\n", skyline.Clean(a.Name), a.Commits)
	}
	_, _ = fmt.Fprintf(bw, "TOTAL files=%d commits=%d\n", m.FileCount(), m.Total())
	return bw.Flush()
}
