package plain

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/scene/territory"
)

func TestWriteMap(t *testing.T) {
	h := &history.History{Repo: "demo"}
	for i := 0; i < 12; i++ {
		var ch []history.Change
		for j := 0; j < 5; j++ {
			ch = append(ch, history.Change{Status: 'A', Path: fmt.Sprintf("d%d/f%d_%d.go", i%3, i, j)})
		}
		h.Commits = append(h.Commits, history.Commit{
			Short: fmt.Sprintf("%07d", i), Author: fmt.Sprintf("a%d", i%2),
			Date: fmt.Sprintf("2020-01-%02d", i+1), Changes: ch,
		})
	}
	for _, shape := range []territory.Shape{territory.Blocks, territory.Colony} {
		m := territory.New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, 6), 12, shape)
		var out bytes.Buffer
		if err := WriteMap(&out, m, 6); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		for _, want := range []string{"FRAME 1 COMMIT ", "\nTILE ", "\nTERRITORY d0\t", "\nAUTHOR a0\t6\n", "SUMMARY\n", "TOTAL files=60 commits=12\n"} {
			if !strings.Contains(s, want) {
				t.Errorf("shape %d: no %q in\n%s", shape, want, s)
			}
		}
		if strings.Count(s, "FRAME ") != 6 {
			t.Errorf("shape %d: %d frames, want 6", shape, strings.Count(s, "FRAME "))
		}
		if strings.Contains(s, "\x1b") {
			t.Errorf("shape %d: an escape sequence in the plain output", shape)
		}
	}
}
