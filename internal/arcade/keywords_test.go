package arcade

import (
	"encoding/json"
	"fmt"
	"path/filepath"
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
		{"fix(parser): handle empty tokenizer", map[string]float64{"parser": 2.2, "tokenizer": 1}},
		{"storage: add compaction", map[string]float64{"storage": 2.2, "compaction": 1}},
		{"storage/engine: stale entries", map[string]float64{"engine": 2.2, "stale": 1, "entries": 1, "stale entries": 1.25}},
		{"Rename parseHeader helper", nil}, // checked below
		{"Merge branch 'feature' into main", nil},
		{"Revert \"faster hash table\"", nil},
		{"initial commit", nil},
		{"Aggiunta gestione degli errori di rete", map[string]float64{"errori": 1, "rete": 1}},
		{"Corretto l'ordinamento dell'indice", map[string]float64{"ordinamento": 1, "indice": 1}},
		{"Release v1.2.3, see https://example.org/path and 0abc123def", nil},
		{"Thanks to Lovelace for the compaction", map[string]float64{"compaction": 1}}, // the name of an author is left out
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
	if d.Authors.Keywords == nil || len(d.Authors.Keywords) != 0 || d.Sediments.Candidates == nil || len(d.Sediments.Candidates) != 0 {
		t.Errorf("keywords %v and %v", d.Authors.Keywords, d.Sediments.Candidates)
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
	if len(d.Sediments.Candidates) == 0 {
		t.Fatal("no candidates")
	}
	k := d.Sediments.Candidates[0]
	if !strings.Contains(k.Text, "handshake") && !strings.Contains(k.Text, "rework") || d.People[k.Person] != "Ada" {
		t.Errorf("keyword %+v", k)
	}
	if g := d.Sediments.Groups[k.Where]; g != "net" {
		t.Errorf("fired to the group %q, most of the files are in net", g)
	}
}

// The lists have two groups of general words: those that are never used, and general nouns, which are
// used only in a pair with a word that is not general. The names of features, modules and formats are in neither.
func TestTheStopListsKeepGeneralWordsOutAndFeaturesIn(t *testing.T) {
	v := newVocabulary(nil)
	for _, w := range []string{
		// adverbs and adjectives
		"according", "accordingly", "different", "consistent", "usually", "directly", "automatically", "rather", "dead", "broken", "several", "following", "precise",
		// verbs of commit messages, in their forms
		"adjust", "adjusted", "adjusts", "adjusting", "modify", "modified", "modifies", "modifications", "replaced", "rewrote", "rewording", "bump",
		"clarify", "clarified", "clarifications", "resolves", "enhance", "enhanced", "standardizes", "sanitize", "addressed", "simplifications", "backports", "put", "try",
		// pronouns and prepositions
		"about", "their", "because", "between",
		// Italian
		"rinominato", "semplificato", "generalmente", "diverso",
	} {
		if got := v.classify(w); got != never {
			t.Errorf("%q is a word that is never used, and is %d", w, got)
		}
	}
	for _, w := range []string{
		"info", "information", "report", "example", "examples", "result", "command", "commands", "section", "requirement", "sentence", "argument", "word", "text", "task", "source",
		"address", "context", "type", "list", "build", "page", "replace", "checking", "esempio", "risultato", "comandi", "sezione",
	} {
		if got := v.classify(w); got != general {
			t.Errorf("%q is a general noun, used only in a pair, and is %d", w, got)
		}
	}
	for _, w := range []string{
		"fts5", "wal", "opfs", "btree", "rtree", "json1", "optimizer", "returning", "join", "order", "cluster", "sentinel", "lua", "modules", "streams",
		"hyperloglog", "quicklist", "ziplist", "rewrite", "aof", "tls", "asciidoctor", "epub", "submodules", "index", "window", "format", "client", "cover",
		"generated", "recover", "mode", "slow", "free", "object", "objects", "table", "menu", "schema", "isolation", "vacuum", "book", "properties", "wrappers",
	} {
		if got := v.classify(w); got != usable {
			t.Errorf("%q names a feature, a module or a format and is not a word of its own: %d", w, got)
		}
	}
	for w := range v.pairs {
		if v.stop[w] {
			t.Errorf("%q is in both groups", w)
		}
	}
}

// Pairs that name a feature are candidates, though one of their words is general; pairs of general
// words, and pairs with an adverb, an adjective, a pronoun or a verb of commit messages, are not.
func TestPairsWithAGeneralNounAreCandidates(t *testing.T) {
	v := newVocabulary(nil)
	for _, c := range []struct {
		subject string
		want    []string
		not     []string
	}{
		{"Add text properties and text objects", []string{"text properties", "text objects"}, []string{"text", "add text"}},
		{"Fix virtual text, and virtual replace mode", []string{"virtual text", "virtual replace"}, []string{"text", "replace"}},
		{"Improve spell checking", []string{"spell checking"}, []string{"checking", "improve spell"}},
		{"Blocking commands, the expire command and the command table", []string{"blocking commands", "expire command", "command table"}, []string{"command", "commands", "command table the"}},
		{"Add a context menu and text wrappers", []string{"context menu", "text wrappers"}, []string{"context", "add context"}},
		{"Update the address book and the information schema", []string{"address book", "information schema"}, []string{"address", "information"}},
		{"Set TRANSACTION ISOLATION and RBU vacuum", []string{"transaction isolation", "rbu vacuum"}, nil},
		{"Fix the broken build and dead links", nil, []string{"broken build", "dead links", "build", "links", "broken", "dead"}},
		{"Use a different name, precise about it", nil, []string{"different name", "precise about", "name", "about it"}},
		{"Bump client and the section about it", []string{"client"}, []string{"bump client", "section about", "section", "about"}},
		{"The command text, the build report and the list of types", nil, []string{"command text", "build report", "list types", "report", "list"}},
	} {
		got := v.termsOf(c.subject)
		for _, w := range c.want {
			if got[w] == 0 {
				t.Errorf("%q: %q is not a candidate: %v", c.subject, w, got)
			}
		}
		for _, w := range c.not {
			if got[w] != 0 {
				t.Errorf("%q: %q is a candidate", c.subject, w)
			}
		}
	}
}

// Subjects like those that gave generic keywords: what is left says what the work was about.
func TestTermsOfSubjectsWithGeneralWords(t *testing.T) {
	v := newVocabulary(nil)
	for _, c := range []struct {
		subject string
		want    []string // the words that are kept, single ones
		not     []string
	}{
		{"Adjust the info to be consistent and usually different", nil, []string{"adjust", "info", "consistent", "usually", "different"}},
		{"Enhance the report of the RETURNING clause", []string{"returning", "clause"}, []string{"enhance", "report"}},
		{"Clarifications on the quicklist and the ziplist examples", []string{"quicklist", "ziplist"}, []string{"clarifications", "examples"}},
		{"Aggiunto un esempio per i comandi fts5", []string{"fts5"}, []string{"esempio", "comandi"}},
	} {
		got := v.termsOf(c.subject)
		for _, w := range c.want {
			if got[w] == 0 {
				t.Errorf("%q: %q is not a keyword: %v", c.subject, w, got)
			}
		}
		for _, w := range c.not {
			if got[w] != 0 {
				t.Errorf("%q: %q is a keyword", c.subject, w)
			}
		}
	}
}

// The candidates for the sediments of three invented histories, which Node chooses from (chooseKeywords in
// sediments.js) and compares with the words that Go chose before the choice moved to the page.
func TestCandidatesOfTheKeywordHistories(t *testing.T) {
	type entry struct {
		Name       string          `json:"name"`
		AutoLength float64         `json:"autoSeconds"`
		Weights    []int           `json:"weights"`
		Candidates [][]interface{} `json:"candidates"`
	}
	var out struct {
		Histories []entry `json:"histories"`
	}
	for _, kh := range keywordHistories() {
		d, err := Build(kh.History, kh.Name, autoLength)
		if err != nil {
			t.Fatal(err)
		}
		rows := [][]interface{}{}
		for _, k := range d.Sediments.Candidates {
			rows = append(rows, []interface{}{k.Interval, k.Where, k.Person, k.Text})
		}
		out.Histories = append(out.Histories, entry{kh.Name, d.AutoSeconds, d.Sediments.Weights, rows})
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, filepath.Join("page", "test", "testdata", "candidates.json"), string(b)+"\n")
}
