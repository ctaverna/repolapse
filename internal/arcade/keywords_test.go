package arcade

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

func TestTermsOfSubjects(t *testing.T) {
	v := newVocabulary([]string{"Ada Lovelace"})
	for _, c := range []struct {
		subject string
		want    map[string]float64
	}{
		{"Faster hash table resizing (#123)", map[string]float64{
			"faster": 1, "hash": 1, "table": 1, "resizing": 1,
			"faster hash": 1.25, "hash table": 1.25, "table resizing": 1.25}},
		{"fix(parser): handle empty input", map[string]float64{"parser": 2.2, "input": 1}},
		{"storage: add compaction", map[string]float64{"storage": 2.2, "compaction": 1}},
		{"storage/engine: stale entries", map[string]float64{"engine": 2.2, "stale": 1, "entries": 1, "stale entries": 1.25}},
		{"Rename parseHeader helper", nil}, // checked below
		{"Merge branch 'feature' into main", nil},
		{"Revert \"faster hash table\"", nil},
		{"initial commit", nil},
		{"Aggiunta gestione degli errori di rete", map[string]float64{"errori": 1, "rete": 1}},
		{"Corretto l'ordinamento dell'indice", map[string]float64{"ordinamento": 1, "indice": 1}},
		{"Release v1.2.3, see https://example.org/path and 0abc123def", map[string]float64{"release": 1}},
		{"Thanks to Lovelace for the report", map[string]float64{"report": 1}}, // the name of an author is left out
		{"Open main.go and README.md, then config.yml", map[string]float64{"open": 1}},
		{"update 12 34 5678", map[string]float64{}},
		{"", nil},
	} {
		got := v.termsOf(c.subject)
		if c.subject == "Rename parseHeader helper" {
			// A capital inside a word counts more than a plain one.
			if got["parseheader"] != 1.35 || got["helper"] != 1 || got["parseheader helper"] != 1.25 {
				t.Errorf("%q gave %v", c.subject, got)
			}
			continue
		}
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q gave %v, want %v", c.subject, got, c.want)
		}
	}
}

func TestWordsAreWrittenAsTheyAreMostOftenWritten(t *testing.T) {
	v := newVocabulary(nil)
	for _, s := range []string{"Compaction fix", "compaction again", "compaction later", "COMPACTION now"} {
		v.termsOf(s)
	}
	if got := v.written("compaction"); got != "compaction" {
		t.Errorf("written as %q", got)
	}
	// Two spellings as often as each other: the first.
	v = newVocabulary(nil)
	v.termsOf("Retries soon")
	v.termsOf("retries later")
	if got := v.written("retries"); got != "Retries" {
		t.Errorf("written as %q, want the first", got)
	}
}

func TestTheStopListsAreInEnglishAndItalian(t *testing.T) {
	v := newVocabulary(nil)
	for _, w := range []string{"the", "with", "added", "fixes", "della", "aggiunto", "gennaio", "monday"} {
		if !v.stop[w] {
			t.Errorf("%q is not in the lists", w)
		}
	}
	for w := range v.stop {
		if w != strings.ToLower(w) || strings.ContainsAny(w, " #") {
			t.Errorf("%q is not a word in lower case", w)
		}
	}
	if len(v.stop) < 400 {
		t.Errorf("%d words in the lists", len(v.stop))
	}
}

// topic makes the commits of a person who works on a word for a while.
func topic(author, word string, from, step, count int) []history.Commit {
	var commits []history.Commit
	for k := 0; k < count; k++ {
		commits = append(commits, atInterval(author, from+k*step, modified(fmt.Sprintf("src/%s.go", word))...))
		commits[len(commits)-1].Subject = word + " handling"
	}
	return commits
}

func TestKeywordsSayWhatEachPersonWorkedOn(t *testing.T) {
	var commits []history.Commit
	commits = append(commits, topic("Ada", "compaction", 10, 2, 8)...)
	commits = append(commits, topic("Bo", "serializer", 12, 2, 8)...)
	// Words in many commits say nothing of one person.
	for _, who := range []string{"Ada", "Bo", "Cy"} {
		for k := 0; k < 30; k++ {
			c := atInterval(who, 100+k)
			c.Subject = "tidy things"
			commits = append(commits, c)
		}
	}
	d := build(t, commits...)
	ada, bo := personIndex(d, "Ada"), personIndex(d, "Bo")
	found := map[int]string{}
	for _, k := range d.Authors.Keywords {
		found[k.Person] += " " + k.Text
		if k.Interval < 0 || k.Interval >= len(d.Counts) || k.Where < 0 || k.Where >= len(d.Authors.Lanes) {
			t.Errorf("keyword %+v out of place", k)
		}
	}
	if !strings.Contains(found[ada], "compaction") || strings.Contains(found[ada], "serializer") {
		t.Errorf("keywords of Ada: %q", found[ada])
	}
	if !strings.Contains(found[bo], "serializer") || strings.Contains(found[bo], "compaction") {
		t.Errorf("keywords of Bo: %q", found[bo])
	}
	// The keyword is in the shaft of its person, at the time.
	for _, k := range d.Authors.Keywords {
		if got := laneOf(d, d.People[k.Person], k.Interval); got != k.Where {
			t.Errorf("keyword %q of %s at %d is in shaft %d, the person is in %d", k.Text, d.People[k.Person], k.Interval, k.Where, got)
		}
	}
}

func TestTheSameKeywordDoesNotComeBackAtOnce(t *testing.T) {
	var commits []history.Commit
	// Every ten intervals, a commit about "compaction" and one about a word of its own.
	for k := 0; k < 12; k++ {
		c := atInterval("Ada", 20+k*10)
		c.Subject = fmt.Sprintf("compaction %s", []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliet", "kilo", "lima"}[k])
		commits = append(commits, c)
	}
	d := build(t, commits...)
	var texts []string
	for _, k := range d.Authors.Keywords {
		if k.Person == personIndex(d, "Ada") {
			texts = append(texts, k.Text)
		}
	}
	if len(texts) < 4 {
		t.Fatalf("only %d keywords: %q", len(texts), texts)
	}
	for i := 1; i < len(texts); i++ {
		if texts[i] == texts[i-1] {
			t.Errorf("%q twice in a row in %q", texts[i], texts)
		}
	}
}

// mostIn is the most keywords, of the same shaft or of all, that any window of 40 intervals holds.
func mostIn(keywords []Keyword, shaft int) int {
	most := 0
	for _, a := range keywords {
		n := 0
		for _, b := range keywords {
			if d := b.Interval - a.Interval; d >= 0 && d < windowSize && (shaft < 0 || b.Where == shaft) {
				n++
			}
		}
		most = max(most, n)
	}
	return most
}

func TestKeywordsHaveLimits(t *testing.T) {
	var all []Keyword
	// 30 keywords in one shaft, 2 intervals apart: at most four in 40 intervals, and 4 apart.
	for k := 0; k < 30; k++ {
		all = append(all, Keyword{Interval: 100 + 2*k, Where: 0, Text: fmt.Sprintf("word%d", k), Score: 50 - float64(k)})
	}
	got := limitKeywords(append([]Keyword(nil), all...))
	if most := mostIn(got, 0); most > perShaft || most < perShaft {
		t.Errorf("%d keywords of one shaft in a window of 40 intervals, want %d", most, perShaft)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Interval-got[i-1].Interval < minGap {
			t.Errorf("%v and %v are less than %d intervals apart", got[i-1], got[i], minGap)
		}
	}
	if len(got) == 0 || got[0].Text != "word0" {
		t.Errorf("the best keyword is not kept: %v", got)
	}

	// 20 shafts at the same time: 14 in all.
	all = nil
	for k := 0; k < 20; k++ {
		all = append(all, Keyword{Interval: 200, Where: k, Text: fmt.Sprintf("shaft%d", k), Score: float64(k)})
	}
	if got := limitKeywords(all); len(got) != perWindow || mostIn(got, -1) != perWindow {
		t.Errorf("%d keywords at one time, want %d", len(got), perWindow)
	}
	// Far apart in time they do not count against each other.
	all = nil
	for k := 0; k < 20; k++ {
		all = append(all, Keyword{Interval: 40 * k, Where: 0, Text: fmt.Sprintf("later%d", k), Score: 5})
	}
	if got := limitKeywords(all); len(got) != 20 {
		t.Errorf("%d keywords kept of 20 that are 40 intervals apart", len(got))
	}
}

func TestAHistoryWithNoSubjectsHasNoKeywordsAndNoError(t *testing.T) {
	h := invented()
	for i := range h.Commits {
		h.Commits[i].Subject = ""
	}
	d, err := Build(h, "anonymous", autoLength)
	if err != nil {
		t.Fatal(err)
	}
	if d.Authors.Keywords == nil || len(d.Authors.Keywords) != 0 || d.Sediments.Keywords == nil || len(d.Sediments.Keywords) != 0 {
		t.Errorf("keywords %v and %v", d.Authors.Keywords, d.Sediments.Keywords)
	}
}

func TestSedimentKeywordsAreFiredToTheGroupOfTheChanges(t *testing.T) {
	var commits []history.Commit
	for k := 0; k < 6; k++ {
		c := atInterval("Ada", 10+k*3, modified("net/a.go", "net/b.go", "docs/x.md")...)
		c.Subject = "rework handshake"
		commits = append(commits, c)
	}
	for k := 0; k < 30; k++ { // files to make folders of their own
		commits = append(commits, atInterval("Bo", 100+k, added(fmt.Sprintf("net/f%d.go", k), fmt.Sprintf("docs/f%d.md", k))...))
	}
	d := build(t, commits...)
	if len(d.Sediments.Keywords) == 0 {
		t.Fatal("no keywords")
	}
	k := d.Sediments.Keywords[0]
	if !strings.Contains(k.Text, "handshake") && !strings.Contains(k.Text, "rework") || d.People[k.Person] != "Ada" {
		t.Errorf("keyword %+v", k)
	}
	if g := d.Sediments.Groups[k.Where]; g != "net" {
		t.Errorf("fired to the group %q, most of the files are in net", g)
	}
	if limit := sedimentsPerSecond * d.Seconds; float64(len(d.Sediments.Keywords)) > limit {
		t.Errorf("%d keywords for %v seconds", len(d.Sediments.Keywords), d.Seconds)
	}
}
