package skyline

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files")

// shrinkRepo is a small repository in which a directory is added and then
// removed, and files are modified, by two authors.
func shrinkRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	for i := 0; i < 5; i++ {
		r.Write(fmt.Sprintf("app/f%d.go", i), "x")
		r.Write(fmt.Sprintf("lib/g%d.go", i), "x")
		r.Commit(fmt.Sprintf("start %d", i))
	}
	r.Author("Grace Hopper")
	for i := 0; i < 8; i++ {
		r.Write(fmt.Sprintf("tmp/t%d.go", i), "x")
	}
	r.Commit("add scratch files")
	r.Write("app/f0.go", "changed")
	r.Commit("edit")
	for i := 0; i < 8; i++ {
		r.Remove(fmt.Sprintf("tmp/t%d.go", i))
	}
	r.Commit("remove scratch files")
	r.Author("Ada Lovelace")
	r.Write("doc/readme.md", "r")
	r.Commit("docs")
	return r
}

// frameGolden replays a repository at 80 by 24 and writes the picture of a few
// frames, as text plus a hash of every rune and colour.
func frameGolden(t *testing.T, r *testrepo.Repo, frames []int) string {
	t.Helper()
	h := load(t, r)
	const total = 12
	c := New(plan.Build(h, 0), h, Schedule(h.Commits, total), 12)
	c.SetLayout(NewLayout(80, 24))
	c.SetName("acme")
	want := map[int]bool{}
	for _, f := range frames {
		want[f] = true
	}
	var sb strings.Builder
	for f := 1; f <= frames[len(frames)-1]; f++ {
		c.Update(f)
		if !want[f] {
			continue
		}
		g := c.Render(f)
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
		name   string
		repo   func(*testing.T) *testrepo.Repo
		frames []int
	}{
		// 12 frames; the last two (13 and 14) are held, with the summary.
		{"city", buildRepo, []int{2, 6, 12, 13}},
		{"shrink", shrinkRepo, []int{3, 8, 12, 13}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := frameGolden(t, c.repo(t), c.frames)
			path := filepath.Join("testdata", c.name+".golden")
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
				t.Fatalf("%v (run with -update to create it)", err)
			}
			// A checkout on Windows may have turned line ends into "\r\n".
			wantText := strings.ReplaceAll(string(want), "\r\n", "\n")
			if got != wantText {
				t.Errorf("the frames differ from %s (run with -update after checking the change)\n%s", path, firstDifference(wantText, got))
			}
		})
	}
}

// firstDifference describes where two texts first differ.
func firstDifference(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < min(len(w), len(g)); i++ {
		if w[i] != g[i] {
			return fmt.Sprintf("line %d:\n  want %q\n  got  %q", i+1, w[i], g[i])
		}
	}
	return fmt.Sprintf("one has %d lines, the other %d", len(w), len(g))
}
