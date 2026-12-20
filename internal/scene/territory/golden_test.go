package territory

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files")

// goldenHistory grows three folders, moves one of them and deletes another,
// by three authors.
func goldenHistory() *history.History {
	var cs []commit
	for i := 0; i < 24; i++ {
		cs = append(cs, commit{author: []string{"ann", "bob", "cyd"}[i%3], date: date(i * 9),
			adds: []string{fmt.Sprintf("app/a%d.go", i), fmt.Sprintf("lib/l%d.go", i), fmt.Sprintf("doc/d%d.md", i/2)}})
	}
	var dels, adds []string
	for i := 0; i < 12; i++ {
		dels = append(dels, fmt.Sprintf("lib/l%d.go", i))
		adds = append(adds, fmt.Sprintf("pkg/l%d.go", i))
	}
	cs = append(cs, commit{author: "bob", date: date(240), dels: dels, adds: adds})
	cs = append(cs, commit{author: "ann", date: date(250), mods: []string{"app/a0.go", "app/a1.go"}})
	return build(cs...)
}

// frameGolden replays the history at 80 by 24 in a shape and writes the
// picture of a few frames, as text plus a hash of every rune and colour.
func frameGolden(shape Shape, frames []int) string {
	h := goldenHistory()
	m := New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, 24), 12, shape)
	m.SetName("acme")
	m.SetHUD(AllHUD)
	m.SetSize(80, 24)
	want := map[int]bool{}
	for _, f := range frames {
		want[f] = true
	}
	var sb strings.Builder
	for f := 1; f <= frames[len(frames)-1]; f++ {
		m.Update(f)
		if !want[f] {
			continue
		}
		g := m.Render(f)
		fmt.Fprintf(&sb, "--- frame %d  hash %016x\n", f, g.Hash())
		for _, line := range g.Lines() {
			sb.WriteString(strings.TrimRight(line, " "))
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func TestGoldenFrames(t *testing.T) {
	cases := []struct {
		name  string
		shape Shape
	}{{"treemap", Blocks}, {"petri", Colony}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// 24 frames, then the summary.
			got := frameGolden(c.shape, []int{2, 12, 24, 25})
			path := filepath.Join("testdata", c.name+goldenSuffix())
			if *updateGolden {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create it); the frames are:\n%s", err, got)
			}
			if wantText := strings.ReplaceAll(string(want), "\r\n", "\n"); got != wantText {
				t.Errorf("the frames differ from %s (run with -update after checking the change); they are:\n%s", path, got)
			}
		})
	}
}

// goldenSuffix is the end of the name of the golden files for this machine.
// Go fuses a multiplication and an addition into one instruction on some
// processors, which rounds once instead of twice; the map is made of many
// such sums (noise, forces, colours), and a difference in the last bit can
// move a colony by a site. So those processors have golden files of their
// own.
func goldenSuffix() string {
	switch runtime.GOARCH {
	case "arm64", "ppc64", "ppc64le", "s390x", "riscv64", "loong64":
		return ".fma.golden"
	}
	return ".golden"
}
