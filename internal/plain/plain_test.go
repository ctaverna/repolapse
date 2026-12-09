package plain

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// render replays a repository and returns its plain output.
func render(t *testing.T, r *testrepo.Repo, frames int) string {
	t.Helper()
	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	c := skyline.New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, frames), 12)
	var buf bytes.Buffer
	if err := Write(&buf, c, frames); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// linearRepo: three directories, two authors, a modification and deletions.
func linearRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	for i := 0; i < 4; i++ {
		for j := 0; j < 5; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Author("Grace Hopper")
	r.Write("doc/readme.md", "r")
	r.Commit("docs")
	r.Write("src/m0/f0.go", "changed")
	r.Commit("modify")
	r.Remove("src/m1/f1.go")
	r.Commit("delete")
	return r
}

// mergeRepo: a merge, a second author and a file that comes back.
func mergeRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	r.Write("a.txt", "a")
	r.Write("lib/x.go", "x")
	r.Commit("start")
	r.Git("checkout", "-q", "-b", "side")
	r.Author("Grace Hopper")
	r.Write("side/s.txt", "s")
	r.Commit("side work")
	r.Git("checkout", "-q", "main")
	r.Author("Ada Lovelace")
	r.Remove("a.txt")
	r.Commit("main work")
	r.Tick()
	r.Git("merge", "-q", "--no-ff", "-m", "merge", "side")
	r.Write("a.txt", "again")
	r.Commit("a is back")
	return r
}

type frame struct {
	n, commit, total int
	date, hash       string
	scale            float64
	buildings        []building
	authors          []author
}

type building struct {
	name         string
	files, floor int
}

type author struct {
	name string
	n    int
}

type summary struct {
	authors []author
	files   int
	commits int
}

var (
	frameRE = regexp.MustCompile(`^FRAME (\d+) COMMIT (\d+)/(\d+) (\d{4}-\d{2}-\d{2}) ([0-9a-f]+)$`)
	totalRE = regexp.MustCompile(`^TOTAL files=(\d+) commits=(\d+)$`)
)

// parse reads the plain format as the benchmark's checker does.
func parse(t *testing.T, out string) ([]frame, summary) {
	t.Helper()
	var frames []frame
	var sum summary
	var cur *frame
	inSummary := false
	for i, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		fail := func(msg string) { t.Fatalf("line %d (%q): %s", i+1, line, msg) }
		if inSummary {
			switch {
			case strings.HasPrefix(line, "AUTHOR "):
				name, n := splitTab(t, line[7:])
				sum.authors = append(sum.authors, author{name, n})
			case totalRE.MatchString(line):
				m := totalRE.FindStringSubmatch(line)
				sum.files, _ = strconv.Atoi(m[1])
				sum.commits, _ = strconv.Atoi(m[2])
			default:
				fail("unexpected line in the summary")
			}
			continue
		}
		switch {
		case frameRE.MatchString(line):
			m := frameRE.FindStringSubmatch(line)
			f := frame{date: m[4], hash: m[5]}
			f.n, _ = strconv.Atoi(m[1])
			f.commit, _ = strconv.Atoi(m[2])
			f.total, _ = strconv.Atoi(m[3])
			frames = append(frames, f)
			cur = &frames[len(frames)-1]
		case line == "SUMMARY":
			inSummary = true
		case strings.HasPrefix(line, "SCALE ") && cur != nil:
			v, err := strconv.ParseFloat(line[6:], 64)
			if err != nil {
				fail("bad scale")
			}
			cur.scale = v
		case strings.HasPrefix(line, "BUILDING ") && cur != nil:
			parts := strings.Split(line[9:], "\t")
			if len(parts) != 3 {
				fail("a BUILDING line needs three tab-separated fields")
			}
			files, _ := strconv.Atoi(parts[1])
			floors, _ := strconv.Atoi(parts[2])
			cur.buildings = append(cur.buildings, building{parts[0], files, floors})
		case strings.HasPrefix(line, "AUTHOR ") && cur != nil:
			name, n := splitTab(t, line[7:])
			cur.authors = append(cur.authors, author{name, n})
		case line == "":
		default:
			fail("unexpected line")
		}
	}
	return frames, sum
}

func splitTab(t *testing.T, s string) (string, int) {
	t.Helper()
	i := strings.LastIndexByte(s, '\t')
	if i < 0 {
		t.Fatalf("no tab in %q", s)
	}
	n, err := strconv.Atoi(s[i+1:])
	if err != nil {
		t.Fatalf("bad count in %q", s)
	}
	return s[:i], n
}

// check runs, on the output, the hard checks of the benchmark's checker.
func check(t *testing.T, out string, r *testrepo.Repo, frames int) {
	t.Helper()
	if strings.Contains(out, "\x1b") {
		t.Errorf("the output has escape sequences")
	}
	fr, sum := parse(t, out)
	if len(fr) != frames {
		t.Fatalf("%d frames, want %d", len(fr), frames)
	}
	nCommits, _ := strconv.Atoi(r.Git("rev-list", "--count", "HEAD"))
	files := len(strings.Split(r.Git("ls-tree", "-r", "--name-only", "HEAD"), "\n"))
	head := r.Git("rev-parse", "HEAD")

	for i, f := range fr {
		if f.n != i+1 {
			t.Fatalf("frame %d is numbered %d", i+1, f.n)
		}
		if f.total != nCommits {
			t.Fatalf("frame %d: total %d, want %d", f.n, f.total, nCommits)
		}
		if len(f.authors) > BillboardSize {
			t.Fatalf("frame %d: %d authors on the billboard", f.n, len(f.authors))
		}
		if f.scale <= 0 {
			t.Fatalf("frame %d: scale %v", f.n, f.scale)
		}
		for _, b := range f.buildings {
			if want := int(math.Ceil(float64(b.files) / f.scale)); b.floor != want {
				t.Fatalf("frame %d: building %q has %d floors for %d files at scale %v, want %d",
					f.n, b.name, b.floor, b.files, f.scale, want)
			}
		}
		if i > 0 {
			p := fr[i-1]
			if f.commit < p.commit {
				t.Fatalf("frame %d: the commit index goes backwards", f.n)
			}
			if f.scale < p.scale {
				t.Fatalf("frame %d: the scale goes down, %v after %v", f.n, f.scale, p.scale)
			}
			if f.scale/p.scale > 1.25+1e-9 {
				t.Fatalf("frame %d: the scale grows by more than 25%%, %v after %v", f.n, f.scale, p.scale)
			}
		}
	}
	last := fr[len(fr)-1]
	if last.commit != nCommits {
		t.Errorf("the last frame is at commit %d of %d", last.commit, nCommits)
	}
	if !strings.HasPrefix(head, last.hash) {
		t.Errorf("the last frame shows %s, want a prefix of %s", last.hash, head)
	}
	sumFiles := 0
	for _, b := range last.buildings {
		sumFiles += b.files
	}
	if sumFiles != files {
		t.Errorf("the buildings of the last frame hold %d files, git has %d", sumFiles, files)
	}
	if sum.files != files || sum.commits != nCommits {
		t.Errorf("TOTAL files=%d commits=%d, want %d and %d", sum.files, sum.commits, files, nCommits)
	}

	want := map[string]int{}
	for _, line := range strings.Split(r.Git("shortlog", "-sn", "HEAD"), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		n, _ := strconv.Atoi(parts[0])
		want[parts[1]] = n
	}
	got := map[string]int{}
	for _, a := range sum.authors {
		got[a.name] = a.n
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("summary authors %v, git shortlog %v", got, want)
	}
	if !sort.SliceIsSorted(sum.authors, func(i, j int) bool {
		a, b := sum.authors[i], sum.authors[j]
		return a.n > b.n || (a.n == b.n && a.name < b.name)
	}) {
		t.Errorf("the summary authors are not sorted by count and name: %v", sum.authors)
	}
}

func TestPlainPassesTheChecks(t *testing.T) {
	cases := []struct {
		name   string
		repo   func(*testing.T) *testrepo.Repo
		frames int
	}{
		{"linear", linearRepo, 12},
		{"linear one frame per commit", linearRepo, 8},
		{"linear one frame", linearRepo, 1},
		{"merge", mergeRepo, 10},
		{"more frames than commits", mergeRepo, 40},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := c.repo(t)
			check(t, render(t, r, c.frames), r, c.frames)
		})
	}
}

func TestGolden(t *testing.T) {
	cases := []struct {
		name string
		repo func(*testing.T) *testrepo.Repo
	}{
		{"linear", linearRepo},
		{"merge", mergeRepo},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := render(t, c.repo(t), 10)
			path := filepath.Join("testdata", c.name+".golden")
			if *update {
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
			if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("the output differs from %s (run with -update after checking the change)\n--- got\n%s", path, got)
			}
		})
	}
}

func TestOutputIsDeterministic(t *testing.T) {
	r := linearRepo(t)
	first := render(t, r, 12)
	for i := 0; i < 3; i++ {
		if got := render(t, r, 12); got != first {
			t.Fatalf("run %d differs from the first", i)
		}
	}
}

func TestWriteReportsWriterErrors(t *testing.T) {
	r := linearRepo(t)
	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	c := skyline.New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, 3), 12)
	if err := Write(failingWriter{}, c, 3); err == nil {
		t.Errorf("a failing writer should give an error")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }
