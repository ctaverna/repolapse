package history

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/testrepo"
)

// lsTree returns the files of a commit, as git itself lists them.
func lsTree(t testing.TB, repo, rev string) map[string]struct{} {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "-c", "core.quotepath=off",
		"ls-tree", "-r", "--name-only", "-z", rev).Output()
	if err != nil {
		t.Fatalf("git ls-tree %s: %v", rev, err)
	}
	set := make(map[string]struct{})
	for _, p := range splitNul(out) {
		set[p] = struct{}{}
	}
	return set
}

func diffSets(got, want map[string]struct{}) (extra, missing []string) {
	for p := range got {
		if _, ok := want[p]; !ok {
			extra = append(extra, p)
		}
	}
	for p := range want {
		if _, ok := got[p]; !ok {
			missing = append(missing, p)
		}
	}
	sort.Strings(extra)
	sort.Strings(missing)
	return
}

// checkReplay replays the history and checks that, after every stride-th
// commit and after the last one, the replayed files are exactly the files git
// says that commit has.
func checkReplay(t testing.TB, h *History, stride int) {
	t.Helper()
	files := make(map[string]struct{})
	for _, p := range h.Initial {
		files[p] = struct{}{}
	}
	for i := range h.Commits {
		c := &h.Commits[i]
		for _, ch := range c.Changes {
			Apply(files, ch)
		}
		if i%stride != 0 && i != len(h.Commits)-1 {
			continue
		}
		extra, missing := diffSets(files, lsTree(t, h.Repo, c.Hash))
		if len(extra) > 0 || len(missing) > 0 {
			t.Fatalf("after commit %d (%s %q): replayed tree differs from git's:\n  extra:   %v\n  missing: %v",
				i+1, c.Short, c.Subject, trimList(extra), trimList(missing))
		}
	}
}

func trimList(l []string) []string {
	if len(l) > 10 {
		return append(l[:10:10], "…")
	}
	return l
}

func load(t testing.TB, r *testrepo.Repo, opts Options) *History {
	t.Helper()
	h, err := Load(context.Background(), r.Dir, opts)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return h
}

func changes(c Commit) []string {
	var out []string
	for _, ch := range c.Changes {
		out = append(out, string(ch.Status)+" "+ch.Path)
	}
	return out
}

func TestLoadLinear(t *testing.T) {
	r := testrepo.New(t)
	c1 := r.Commit("first")
	r.Write("README.md", "hello")
	c2 := r.Commit("add readme")
	r.Write("src/a.go", "1")
	r.Write("src/b/c.go", "2")
	c3 := r.Commit("add sources")
	r.Write("src/a.go", "changed")
	r.Remove("README.md")
	c4 := r.Commit("edit and delete")
	c5 := r.Commit("nothing at all")

	h := load(t, r, Options{})
	if got := len(h.Commits); got != 5 {
		t.Fatalf("commits = %d, want 5", got)
	}
	for i, want := range []string{c1, c2, c3, c4, c5} {
		if h.Commits[i].Hash != want {
			t.Errorf("commit %d = %s, want %s", i, h.Commits[i].Hash, want)
		}
	}
	for i, want := range [][]string{
		nil,
		{"A README.md"},
		{"A src/a.go", "A src/b/c.go"},
		{"D README.md", "M src/a.go"},
		nil,
	} {
		if got := changes(h.Commits[i]); !reflect.DeepEqual(got, want) {
			t.Errorf("commit %d changes = %v, want %v", i, got, want)
		}
	}
	first := h.Commits[0]
	if first.Author != "Ada Lovelace" || first.Subject != "first" {
		t.Errorf("first commit = %q by %q", first.Subject, first.Author)
	}
	if !strings.HasPrefix(first.Hash, first.Short) || first.Short == "" {
		t.Errorf("short hash %q is not a prefix of %q", first.Short, first.Hash)
	}
	// The test clock puts the first commit at 2001-01-01 16:00 UTC.
	// Depending on its version, git writes UTC as "Z" or as "+00:00".
	if first.Date != "2001-01-01" || first.Hour != 16 || (first.TZ != "Z" && first.TZ != "+00:00") {
		t.Errorf("date = %s hour = %v tz = %s", first.Date, first.Hour, first.TZ)
	}
	if want := time.Date(2001, 1, 1, 16, 0, 0, 0, time.UTC).Unix(); first.CTime != want {
		t.Errorf("CTime = %d, want %d", first.CTime, want)
	}
	if len(h.Initial) != 0 {
		t.Errorf("Initial = %v, want empty for a whole history", h.Initial)
	}
	checkReplay(t, h, 1)
	if got := h.Files(); len(got) != 2 {
		t.Errorf("final files = %d, want 2", len(got))
	}
}

func TestLoadMerges(t *testing.T) {
	r := testrepo.New(t)
	r.Write("a.txt", "a")
	r.Write("lib/x.go", "x")
	r.Commit("base")

	r.Git("switch", "-q", "-c", "feature")
	r.Write("f.txt", "f")
	r.Write("a.txt", "a on feature")
	r.Remove("lib/x.go")
	r.Commit("feature work")
	r.Write("lib/y.go", "y")
	r.Commit("more feature work")

	r.Git("switch", "-q", "main")
	r.Write("m.txt", "m")
	r.Write("lib/z.go", "z")
	r.Commit("main work")
	r.Write("n.txt", "n")
	r.Commit("more main work")

	r.Tick()
	r.Git("merge", "-q", "--no-ff", "-m", "merge feature", "feature")
	r.Write("after.txt", "after")
	r.Commit("after the merge")

	r.Git("switch", "-q", "-c", "second", "HEAD~2")
	r.Write("s.txt", "s")
	r.Commit("second branch")
	r.Git("switch", "-q", "main")
	r.Tick()
	r.Git("merge", "-q", "--no-ff", "-m", "merge second", "second")

	h := load(t, r, Options{})
	if len(h.Commits) < 9 {
		t.Fatalf("commits = %d, want at least 9", len(h.Commits))
	}
	checkReplay(t, h, 1)
}

func TestLoadUnrelatedRoots(t *testing.T) {
	r := testrepo.New(t)
	r.Write("main.txt", "m")
	r.Commit("main root")

	r.Git("switch", "-q", "--orphan", "other")
	r.Write("other.txt", "o")
	r.Write("docs/o.md", "o")
	r.Commit("other root")

	r.Git("switch", "-q", "main")
	r.Tick()
	r.Git("merge", "-q", "--allow-unrelated-histories", "-m", "join", "other")

	h := load(t, r, Options{})
	checkReplay(t, h, 1)
	if got := h.Files(); len(got) != 3 {
		t.Errorf("final files = %d, want 3", len(got))
	}
}

func TestLoadUnusualNames(t *testing.T) {
	r := testrepo.New(t)
	names := []string{
		"café/été.txt",
		"dir with space/a b.txt",
		"日本/語.txt",
		"a'quote.txt",
		"hash#and%percent.txt",
	}
	for _, n := range names {
		r.Write(n, n)
	}
	r.Commit("unusual names")

	h := load(t, r, Options{})
	got := h.Files()
	for _, n := range names {
		if _, ok := got[n]; !ok {
			t.Errorf("path %q missing from %v", n, got)
		}
	}
	checkReplay(t, h, 1)
}

func TestLoadAuthorsMatchShortlog(t *testing.T) {
	r := testrepo.New(t)
	for i, who := range []string{"Ada Lovelace", "Grace Hopper", "Ada Lovelace", "Édith Piaf", "Grace Hopper", "Ada Lovelace"} {
		r.Author(who)
		r.Write("f"+strconv.Itoa(i), "x")
		r.Commit("c" + strconv.Itoa(i))
	}
	h := load(t, r, Options{})

	out, err := exec.Command("git", "-C", r.Dir, "shortlog", "-sn", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := make(map[string]int)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		n, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		want[name], _ = strconv.Atoi(n)
	}
	if got := h.Authors(); !reflect.DeepEqual(got, want) {
		t.Errorf("authors = %v, want %v", got, want)
	}
}

func TestLoadWindow(t *testing.T) {
	r := testrepo.New(t)
	var hashes []string
	for i := 0; i < 8; i++ {
		r.Write("file"+strconv.Itoa(i)+".txt", "x")
		r.Write("shared.txt", strconv.Itoa(i))
		hashes = append(hashes, r.Commit("commit "+strconv.Itoa(i)))
	}
	// Commits are six hours apart from 2001-01-01 16:00 UTC: 0 and 1 are on
	// 1 January, 2 starts at 04:00 on 2 January.
	const midnight = "2001-01-02T00:00:00+0000"

	t.Run("since", func(t *testing.T) {
		h := load(t, r, Options{Since: midnight})
		if h.Commits[0].Hash != hashes[2] || len(h.Commits) != 6 {
			t.Fatalf("window starts at %s with %d commits, want %s and 6", h.Commits[0].Hash, len(h.Commits), hashes[2])
		}
		want := lsTree(t, r.Dir, hashes[1])
		if extra, missing := diffSets(sliceSet(h.Initial), want); len(extra)+len(missing) > 0 {
			t.Errorf("Initial differs from the parent's tree: extra %v missing %v", extra, missing)
		}
		checkReplay(t, h, 1)
	})
	t.Run("until", func(t *testing.T) {
		h := load(t, r, Options{Until: midnight})
		if len(h.Commits) != 2 || len(h.Initial) != 0 {
			t.Fatalf("commits = %d initial = %d, want 2 and 0", len(h.Commits), len(h.Initial))
		}
		checkReplay(t, h, 1)
	})
	t.Run("both", func(t *testing.T) {
		h := load(t, r, Options{Since: midnight, Until: "2001-01-03T00:00:00+0000"})
		if len(h.Commits) != 4 {
			t.Fatalf("commits = %d, want 4", len(h.Commits))
		}
		checkReplay(t, h, 1)
	})
	t.Run("empty window", func(t *testing.T) {
		_, err := Load(context.Background(), r.Dir, Options{Since: "2030-01-01T00:00:00+0000"})
		if !errors.Is(err, ErrNoCommits) {
			t.Fatalf("err = %v, want ErrNoCommits", err)
		}
	})
}

func sliceSet(l []string) map[string]struct{} {
	m := make(map[string]struct{}, len(l))
	for _, p := range l {
		m[p] = struct{}{}
	}
	return m
}

func TestLoadErrors(t *testing.T) {
	ctx := context.Background()

	if _, err := Load(ctx, filepath.Join(t.TempDir(), "missing"), Options{}); err == nil {
		t.Error("missing directory: want an error")
	}

	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(ctx, file, Options{}); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file: err = %v, want 'not a directory'", err)
	}

	empty := testrepo.New(t)
	if _, err := Load(ctx, empty.Dir, Options{}); !errors.Is(err, ErrNoCommits) {
		t.Errorf("empty repository: err = %v, want ErrNoCommits", err)
	}

	t.Run("not a repository", func(t *testing.T) {
		// Make sure git does not find a repository in a parent directory.
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
		if _, err := Load(ctx, t.TempDir(), Options{}); !errors.Is(err, ErrNotRepo) {
			t.Errorf("err = %v, want ErrNotRepo", err)
		}
	})
}

func TestLoadCanceled(t *testing.T) {
	r := testrepo.New(t)
	r.Write("a", "a")
	r.Commit("one")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Load(ctx, r.Dir, Options{}); err == nil {
		t.Fatal("canceled context: want an error")
	}
}

func TestParseISO(t *testing.T) {
	for _, tc := range []struct {
		in   string
		date string
		hour float64
		tz   string
	}{
		{"2012-03-28T14:30:11-07:00", "2012-03-28", 14.5, "-07:00"},
		{"1972-07-18T00:00:00+00:00", "1972-07-18", 0, "+00:00"},
		{"2012-03-28T23:59:59Z", "2012-03-28", 23 + 59.0/60, "Z"},
		{"garbage", "garbage", 12, "Z"},
		{"", "", 12, "Z"},
	} {
		date, hour, tz := parseISO(tc.in)
		if date != tc.date || hour != tc.hour || tz != tc.tz {
			t.Errorf("parseISO(%q) = %q %v %q, want %q %v %q", tc.in, date, hour, tz, tc.date, tc.hour, tc.tz)
		}
	}
}

func TestParseDiffTreeRejectsGarbage(t *testing.T) {
	hash := strings.Repeat("a", 40)
	commits := []Commit{{Hash: hash}}
	for name, in := range map[string]string{
		"change before any header": "M\x00file\x00",
		"wrong commit":             strings.Repeat("b", 40) + "\x00",
		"truncated pair":           hash + "\x00M\x00",
		"missing commits":          "",
	} {
		if err := parseDiffTree(bytes.NewReader([]byte(in)), commits); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	// A path that looks like a hash is still just a path.
	in := hash + "\x00A\x00" + strings.Repeat("c", 40) + "\x00"
	commits = []Commit{{Hash: hash}}
	if err := parseDiffTree(bytes.NewReader([]byte(in)), commits); err != nil {
		t.Fatal(err)
	}
	if got := commits[0].Changes; len(got) != 1 || got[0].Path != strings.Repeat("c", 40) {
		t.Errorf("changes = %v", got)
	}
}

// goRepo returns the Go repository set up for the integration tests, or skips.
// Point REPOLAPSE_TEST_GO_REPO at a clone of github.com/golang/go.
func goRepo(t testing.TB) string {
	t.Helper()
	repo := os.Getenv("REPOLAPSE_TEST_GO_REPO")
	if repo == "" {
		t.Skip("REPOLAPSE_TEST_GO_REPO is not set")
	}
	return repo
}

const goUntil = "2012-03-29T00:00:00"

func TestLoadGoRepo(t *testing.T) {
	repo := goRepo(t)
	start := time.Now()
	h, err := Load(context.Background(), repo, Options{Until: goUntil})
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("loaded %d commits, %d authors, %d files in %v", len(h.Commits), len(h.Authors()), len(h.Files()), elapsed)

	count, err := exec.Command("git", "-C", repo, "rev-list", "--count", "--until="+goUntil, "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.TrimSpace(string(count)); strconv.Itoa(len(h.Commits)) != want {
		t.Errorf("commits = %d, git rev-list says %s", len(h.Commits), want)
	}
	out, err := exec.Command("git", "-C", repo, "shortlog", "-sn", "--until="+goUntil, "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := len(strings.Split(strings.TrimSpace(string(out)), "\n")); len(h.Authors()) != want {
		t.Errorf("authors = %d, git shortlog says %d", len(h.Authors()), want)
	}
	checkReplay(t, h, 400)
	if elapsed > 30*time.Second {
		t.Errorf("loading took %v, want a few seconds", elapsed)
	}
}

func BenchmarkLoadGoRepo(b *testing.B) {
	repo := goRepo(b)
	for i := 0; i < b.N; i++ {
		if _, err := Load(context.Background(), repo, Options{Until: goUntil}); err != nil {
			b.Fatal(err)
		}
	}
}
