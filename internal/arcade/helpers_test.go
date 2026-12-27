package arcade

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// everyTwoDays is the length of the intervals of the histories made by atInterval.
const everyTwoDays = 2 * 86400

// firstTime is the committer time of the first commit of those histories.
const firstTime = 1_600_000_000

// atInterval makes a commit that falls in the given interval of a history cut
// with intervals of everyTwoDays, when the history is closed with ends.
func atInterval(author string, interval int, changes ...history.Change) history.Commit {
	return history.Commit{
		Author:  author,
		CTime:   firstTime + int64(interval)*everyTwoDays + 1,
		Subject: "work by " + author,
		Changes: changes,
	}
}

// ends are the two commits that fix the first time and the last of a history
// of the given number of commits, so that it is cut in the intervals of atInterval.
func ends(commits int) (first, last history.Commit) {
	first = atInterval("Zed Zero", 0)
	first.CTime = firstTime
	last = atInterval("Zed Zero", 0)
	last.CTime = firstTime + int64(wantedIntervals(commits))*everyTwoDays - 1
	return first, last
}

func added(paths ...string) []history.Change {
	changes := make([]history.Change, len(paths))
	for i, p := range paths {
		changes[i] = history.Change{Status: 'A', Path: p}
	}
	return changes
}

func removed(paths ...string) []history.Change {
	changes := added(paths...)
	for i := range changes {
		changes[i].Status = 'D'
	}
	return changes
}

func modified(paths ...string) []history.Change {
	changes := added(paths...)
	for i := range changes {
		changes[i].Status = 'M'
	}
	return changes
}

// invented is a small made-up history, for the golden file: five people,
// three folders, a file that is deleted and one that comes back.
func invented() *history.History {
	day := int64(86400)
	t0 := int64(1_500_000_000)
	h := &history.History{Repo: "demo", Initial: []string{"README.md", "src/core.go"}}
	add := func(author string, days int64, subject string, groups ...[]history.Change) {
		var changes []history.Change
		for _, g := range groups {
			changes = append(changes, g...)
		}
		h.Commits = append(h.Commits, history.Commit{Author: author, CTime: t0 + days*day, Subject: subject, Changes: changes})
	}
	add("Ada Example", 0, "core: first parser", modified("src/core.go"))
	add("Ada Example", 1, "core: lexer", added("src/lexer.go", "src/lexer_test.go"))
	add("Bo Sample", 3, "docs: describe the lexer", modified("README.md"), added("docs/lexer.md"))
	add("Cy Specimen", 20, "build: add a makefile", added("Makefile", "assets/logo.png"))
	add("ada example", 21, "core: faster lexer", modified("src/lexer.go", "src/core.go"))
	add("Bo Sample", 60, "docs: remove the old guide", removed("docs/lexer.md"))
	add("Di Fictional", 61, "core: parser errors", modified("src/core.go"), added("src/errors.go"))
	add("Ada Example", 90, "core: report errors", modified("src/errors.go", "src/lexer.go"))
	add("Ed Imaginary", 91, "docs: guide again", added("docs/lexer.md"))
	add("Bo Sample", 120, "Merge branch 'docs'")
	add("Cy Specimen", 150, "build: release script", added("scripts/release.sh"), modified("Makefile"))
	add("Ada Example", 200, "core: tidy", removed("src/lexer_test.go"), modified("src/core.go"))
	return h
}

// randomHistory makes a history from a random source: from none to many
// commits, a few people with odd names, files in a few folders, deletions that
// may name a file that is not there, and times that may go back or reach the ends of int64.
func randomHistory(r *rand.Rand) *history.History {
	authors := []string{"Ada Example", "ada example", "Bo B. Sample", "Bo Sample", "", "\u202eEvil\x00", "x", "Cy", "Di", "Ed", "Flo", "Gus", "Hal", "Ivy", "Jo", "Kai"}
	dirs := []string{"src", "src/deep/er", "docs", "test", "a b", "<script>", "\u00e9t\u00e9", ""}
	names := []string{"main.go", "a.md", "x_test.go", "logo.png", "Makefile", "'quote.js", "</script>.c", "\n.txt"}
	extreme := []int64{-1 << 63, 1<<63 - 1, 0, -1}
	h := &history.History{Repo: "random"}
	for i := r.Intn(8); i > 0; i-- {
		h.Initial = append(h.Initial, dirs[r.Intn(len(dirs))]+"/"+names[r.Intn(len(names))])
	}
	n := 1 + r.Intn(300)
	if r.Intn(8) == 0 {
		n = 1 + r.Intn(3000)
	}
	now := int64(1_000_000_000 + r.Intn(1<<30))
	step := int64(1 + r.Intn(5*86400))
	if r.Intn(4) == 0 {
		step = int64(1 + r.Intn(90))
	}
	for i := 0; i < n; i++ {
		now += int64(r.Intn(int(step) + 1))
		c := history.Commit{
			Author:  authors[r.Intn(len(authors))],
			CTime:   now,
			Subject: []string{"fix the parser", "Merge branch x", "docs: update <b>guide</b>", "", "add 3 tests (#12)"}[r.Intn(5)],
		}
		switch r.Intn(20) {
		case 0:
			c.CTime = extreme[r.Intn(len(extreme))]
		case 1:
			c.CTime = now - int64(r.Intn(1<<20))
		}
		for k := r.Intn(4); k > 0; k-- {
			status := "AMMDT"[r.Intn(5)]
			c.Changes = append(c.Changes, history.Change{Status: status, Path: dirs[r.Intn(len(dirs))] + "/" + names[r.Intn(len(names))]})
		}
		if r.Intn(40) == 0 {
			for k := 0; k < 30; k++ {
				c.Changes = append(c.Changes, history.Change{Status: 'M', Path: fmt.Sprintf("bulk/%d.go", k)})
			}
		}
		h.Commits = append(h.Commits, c)
	}
	return h
}

// checkData checks what must hold of the data of any history.
func checkData(t *testing.T, h *history.History, d *Data) {
	t.Helper()
	n := len(d.Counts)
	if n < 1 || n > maxIntervals {
		t.Fatalf("%d intervals", n)
	}
	total := 0
	for _, c := range d.Counts {
		total += c
	}
	if total != len(h.Commits) || d.Commits != len(h.Commits) {
		t.Errorf("%d commits counted in the intervals, %d in the data, %d in the history", total, d.Commits, len(h.Commits))
	}
	if len(d.Captions) != n || len(d.Authors.Cells) != n || len(d.Authors.Others) != n ||
		len(d.Sediments.Changes) != n || len(d.Sediments.Weights) != n {
		t.Fatalf("lists of %d, %d, %d, %d and %d for %d intervals", len(d.Captions), len(d.Authors.Cells),
			len(d.Authors.Others), len(d.Sediments.Changes), len(d.Sediments.Weights), n)
	}
	checkAuthors(t, d, total)
	checkSediments(t, h, d)
	checkKeywords(t, d)
	for _, w := range d.Sediments.Weights {
		if w < 1 {
			t.Fatalf("an interval that lasts %d", w)
		}
	}
}

func checkAuthors(t *testing.T, d *Data, commits int) {
	t.Helper()
	n := len(d.Counts)
	a := d.Authors
	if len(a.Lanes) > maxLanes+1 {
		t.Errorf("%d lanes", len(a.Lanes))
	}
	worked := 0
	for l, lane := range a.Lanes {
		var spans [][4]int
		for _, s := range lane.Spans {
			spans = append(spans, s)
			if s[0] < 0 || s[1] >= n || s[0] > s[1] || s[2] < -1 || s[2] >= len(d.People) {
				t.Errorf("lane %d: span %v of %d intervals and %d people", l, s, n, len(d.People))
			}
		}
		// No two people in one lane at the same time, and a gap between two stretches.
		sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
		for i := 1; i < len(spans); i++ {
			if spans[i][0] <= spans[i-1][1]+spanGap && spans[i][2] != -1 {
				t.Errorf("lane %d: %v and %v are too near", l, spans[i-1], spans[i])
			}
		}
		for i := 0; i < len(lane.Work); i += 2 {
			worked += lane.Work[i+1]
			if !inSpans(spans, lane.Work[i]) {
				t.Errorf("lane %d: work at interval %d outside its spans %v", l, lane.Work[i], spans)
			}
		}
		for i := 0; i < len(lane.Digs); i += 2 {
			if lane.Digs[i] > lane.Digs[i+1] || i > 0 && lane.Digs[i] <= lane.Digs[i-1] {
				t.Errorf("lane %d: digs %v", l, lane.Digs)
			}
		}
	}
	if worked != commits {
		t.Errorf("the lanes hold %d commits, the history has %d", worked, commits)
	}
	if a.Shown > a.People || a.People != len(d.People) {
		t.Errorf("%d people, %d with a shaft, %d in the data", a.People, a.Shown, len(d.People))
	}
	for _, c := range a.Tunnels {
		if c[1] >= c[2] || c[2] >= len(a.Lanes) || c[0] >= n {
			t.Errorf("tunnel %v between %d lanes", c, len(a.Lanes))
		}
	}
	for _, p := range a.Pauses {
		if p[0] >= len(a.Lanes) || p[1] >= p[2] || p[2] > n || p[3] < 1 {
			t.Errorf("pause %v", p)
		}
	}
}

// checkKeywords checks that the keywords are in their places and within their limits.
func checkKeywords(t *testing.T, d *Data) {
	t.Helper()
	n := len(d.Counts)
	for view, keywords := range map[string][]Keyword{"authors": d.Authors.Keywords, "sediments": d.Sediments.Candidates} {
		shafts := len(d.Authors.Lanes)
		if view == "sediments" {
			shafts = len(d.Sediments.Groups)
		}
		for _, k := range keywords {
			if k.Interval < 0 || k.Interval >= n || k.Where < 0 || k.Where >= shafts || k.Person < 0 || k.Person >= len(d.People) || k.Text == "" {
				t.Errorf("%s: keyword %+v out of place", view, k)
			}
		}
	}
	if most := mostIn(d.Authors.Keywords, -1); most > perWindow {
		t.Errorf("%d keywords in 40 intervals", most)
	}
	for l := range d.Authors.Lanes {
		if most := mostIn(d.Authors.Keywords, l); most > perShaft {
			t.Errorf("%d keywords in 40 intervals in lane %d", most, l)
		}
	}
}

func inSpans(spans [][4]int, interval int) bool {
	for _, s := range spans {
		if interval >= s[0] && interval <= s[1] {
			return true
		}
	}
	return false
}

// checkSediments replays the changes of the data: the files at the end are those of the history.
func checkSediments(t *testing.T, h *history.History, d *Data) {
	t.Helper()
	s := d.Sediments
	if len(s.Paths) != len(s.Group) {
		t.Fatalf("%d paths, %d groups", len(s.Paths), len(s.Group))
	}
	for _, g := range s.Group {
		if g < 0 || g >= len(s.Groups) {
			t.Fatalf("group %d of %d", g, len(s.Groups))
		}
	}
	live := map[int]bool{}
	for _, id := range s.Initial {
		live[id] = true
	}
	for b, list := range s.Changes {
		if len(list)%2 != 0 {
			t.Fatalf("interval %d: odd list", b)
		}
		for i := 0; i < len(list); i += 2 {
			id, person := list[i], list[i+1]
			if person < 0 || person >= len(d.People) {
				t.Fatalf("interval %d: person %d", b, person)
			}
			if id < 0 {
				delete(live, -id-1)
			} else {
				live[id] = true
			}
		}
	}
	want := map[string]bool{}
	for f := range h.Files() {
		if keeps(f, s.Each) {
			want[cleanText(f)] = true
		}
	}
	got := map[string]bool{}
	for id := range live {
		got[s.Paths[id]] = true
	}
	// Two paths that differ only by a character that is cleaned away are one.
	if len(got) != len(want) {
		t.Errorf("%d files at the end, the history has %d (one block for %d files)", len(got), len(want), s.Each)
	}
	for f := range want {
		if !got[f] {
			t.Errorf("%q is in the history at the end and not in the data", f)
		}
	}
}

// golden compares text with a file of testdata, or writes it with -update.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if strings.Contains(name, string(filepath.Separator)) {
		path = name // a file of another folder
	}
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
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
		t.Errorf("the data differs from %s (run with -update after checking the change)\n--- got\n%s", path, got)
	}
}

// lines writes the data with one line for each field, two levels deep, so
// that a golden file can be read and its changes can be seen.
func lines(t *testing.T, d *Data) string {
	t.Helper()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, key := range sortedKeys(top) {
		var sub map[string]json.RawMessage
		if json.Unmarshal(top[key], &sub) != nil || len(sub) == 0 {
			fmt.Fprintf(&out, "%s: %s\n", key, collapseRuns(string(top[key])))
			continue
		}
		for _, k := range sortedKeys(sub) {
			fmt.Fprintf(&out, "%s.%s: %s\n", key, k, collapseRuns(string(sub[k])))
		}
	}
	return out.String()
}

// collapseRuns writes a long run of equal items, such as the empty intervals, as item*count.
func collapseRuns(line string) string {
	items := strings.Split(line, ",")
	var out []string
	for i := 0; i < len(items); {
		j := i
		for j < len(items) && items[j] == items[i] {
			j++
		}
		if j-i >= 8 {
			out = append(out, fmt.Sprintf("%s*%d", items[i], j-i))
		} else {
			out = append(out, items[i:j]...)
		}
		i = j
	}
	return strings.Join(out, ",")
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// The page reads captions and keywords as arrays; the tests read them back.
func (c *Caption) UnmarshalJSON(b []byte) error {
	var a []json.RawMessage
	if err := json.Unmarshal(b, &a); err != nil || len(a) != 2 {
		return fmt.Errorf("a caption is [person, subject]: %s", b)
	}
	if err := json.Unmarshal(a[0], &c.Person); err != nil {
		return err
	}
	return json.Unmarshal(a[1], &c.Subject)
}

func (k *Keyword) UnmarshalJSON(b []byte) error {
	var a []json.RawMessage
	if err := json.Unmarshal(b, &a); err != nil || len(a) != 5 {
		return fmt.Errorf("a keyword has five items: %s", b)
	}
	for i, target := range []any{&k.Interval, &k.Where, &k.Person, &k.Text, &k.Score} {
		if err := json.Unmarshal(a[i], target); err != nil {
			return err
		}
	}
	return nil
}

// keywordHistory is a made-up history with words of its own: each person works on a few topics, whose words
// come in their subjects among general ones, in folders that go with the topics. The names are invented.
func keywordHistory(seed int64, commits, people, folders int) *history.History {
	r := rand.New(rand.NewSource(seed))
	onsets := []string{"bra", "clo", "dre", "fli", "gro", "hel", "jun", "kor", "lum", "mer", "nov", "pla", "qua", "rin", "sol", "tur", "vex", "wil", "yor", "zan"}
	endings := []string{"dar", "fen", "gul", "hox", "ist", "jek", "lop", "mir", "nul", "orb"}
	word := func() string { return onsets[r.Intn(len(onsets))] + endings[r.Intn(len(endings))] }
	topics := make([][]string, people)
	for p := range topics {
		for k := 0; k < 3; k++ {
			topics[p] = append(topics[p], word())
		}
	}
	shared := []string{word(), word(), word(), word()}
	h := &history.History{Repo: "invented"}
	now := int64(1_500_000_000)
	for i := 0; i < commits; i++ {
		// A few people do most of the work.
		p := int(float64(people) * r.Float64() * r.Float64())
		now += int64(3600 + r.Intn(3*86400))
		topic := topics[p][r.Intn(len(topics[p]))]
		subject := topic + " " + word()
		if r.Intn(3) == 0 {
			subject += " and " + shared[r.Intn(len(shared))]
		}
		folder := (p + len(topic)) % folders
		c := history.Commit{Author: fmt.Sprintf("Person %02d", p), CTime: now, Subject: subject}
		for k := r.Intn(4); k >= 0; k-- {
			c.Changes = append(c.Changes, history.Change{Status: 'M', Path: fmt.Sprintf("dir%02d/%s%d.go", folder, topic, r.Intn(6))})
		}
		h.Commits = append(h.Commits, c)
	}
	return h
}

// keywordHistories are the three histories of the tests of the keywords of the sediments: small, medium and large.
func keywordHistories() []struct {
	Name    string
	History *history.History
} {
	return []struct {
		Name    string
		History *history.History
	}{
		{"small", keywordHistory(11, 160, 6, 4)},
		{"medium", keywordHistory(22, 700, 14, 7)},
		{"large", keywordHistory(33, 2200, 30, 12)},
	}
}
