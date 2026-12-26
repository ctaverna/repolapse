package raster

import (
	"fmt"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/replay"
)

// testHistory is a history made in code, with ASCII names only, a year long,
// with four authors, folders, and files that are added, changed and deleted.
// It does not need git.
func testHistory() *history.History {
	h := &history.History{}
	authors := []string{"Ada", "Grace", "Linus", "Margaret"}
	dirs := []string{"src", "docs", "cmd/tool", "internal/core", "test", "web"}
	start := time.Date(2024, 3, 1, 9, 30, 0, 0, time.UTC)
	var live []string
	for i := 0; i < 72; i++ {
		when := start.Add(time.Duration(i) * 124 * time.Hour)
		c := history.Commit{
			Hash:    fmt.Sprintf("%040x", i+1),
			Short:   fmt.Sprintf("%07x", i+1),
			Author:  authors[(i*7+i/3)%len(authors)],
			Date:    when.Format("2006-01-02"),
			Hour:    float64(when.Hour()) + float64(when.Minute())/60,
			TZ:      "Z",
			CTime:   when.Unix(),
			Subject: fmt.Sprintf("Change number %d", i+1),
		}
		for k := 0; k < 1+i%4; k++ {
			p := fmt.Sprintf("%s/file%d.go", dirs[(i+k)%len(dirs)], i*3+k)
			c.Changes = append(c.Changes, history.Change{Status: 'A', Path: p})
			live = append(live, p)
		}
		if i > 4 {
			c.Changes = append(c.Changes, history.Change{Status: 'M', Path: live[i/2]})
		}
		if i%9 == 8 {
			c.Changes = append(c.Changes, history.Change{Status: 'D', Path: live[i/3]})
			live = append(live[:i/3:i/3], live[i/3+1:]...)
		}
		h.Commits = append(h.Commits, c)
	}
	return h
}

// testReplay is a replay of the test history in a look, sized for a layout.
func testReplay(h *history.History, style string, l Layout, fps int, seconds float64) (*replay.Replay, error) {
	look, err := replay.ParseLook(style, "all", "all")
	if err != nil {
		return nil, err
	}
	timing := replay.Timing{Frames: replay.FrameCount(seconds, fps), Pace: replay.PaceCommits}
	rp := replay.New(h, "demo", timing, fps)
	rp.SetLook(look)
	rp.SetSize(l.Cols, l.Rows)
	return rp, nil
}

// runesOf is the set of runes of a grid.
func runesOf(g *cell.Grid, into map[rune]bool) {
	for _, c := range g.Cells {
		into[c.Rune] = true
	}
}
