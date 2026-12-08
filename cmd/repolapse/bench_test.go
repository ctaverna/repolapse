package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// benchHistory is a history of n commits in about forty directories.
func benchHistory(n int) *history.History {
	h := &history.History{}
	authors := []string{"Ada Lovelace", "Grace Hopper", "Linus T", "Margaret H", "Ken T", "Rob P"}
	start := time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		d := start.AddDate(0, 0, i/8)
		cm := history.Commit{
			Hash: fmt.Sprintf("%040x", i+1), Short: fmt.Sprintf("%07x", i+1),
			Author: authors[(i*i+i/3)%len(authors)], Date: d.Format("2006-01-02"),
			Hour: float64((i*7)%24) + 0.5, TZ: "+01:00", CTime: d.Unix() + int64(i%8)*3600,
			Subject: fmt.Sprintf("change number %d", i),
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("dir%02d/sub%d/file%d.go", i%40, i%3, i)}},
		}
		if i%4 == 0 && i > 40 {
			cm.Changes = append(cm.Changes, history.Change{Status: 'M', Path: fmt.Sprintf("dir%02d/sub%d/file%d.go", (i-40)%40, (i-40)%3, i-40)})
		}
		h.Commits = append(h.Commits, cm)
	}
	return h
}

// BenchmarkFrame times one frame of the player's work: Update, Render and
// Encode, at the size of a terminal. At 12 frames per second a frame has
// 83 ms; the aim is to use well under a quarter of that.
func BenchmarkFrame(b *testing.B) {
	hist := benchHistory(12000)
	const frames = 720
	for _, size := range [][2]int{{120, 40}, {200, 60}} {
		b.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(b *testing.B) {
			newCity := func() *skyline.City {
				c := skyline.New(plan.Build(hist, 0), hist, skyline.Schedule(hist.Commits, frames), 12)
				c.SetLayout(skyline.NewLayout(size[0], size[1]))
				c.SetName("bench")
				return c
			}
			c := newCity()
			f := 0
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if f == frames {
					b.StopTimer()
					c, f = newCity(), 0
					b.StartTimer()
				}
				f++
				c.Update(f)
				_ = term.Encode(c.Render(f), term.TrueColor)
			}
		})
	}
}
