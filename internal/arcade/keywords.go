package arcade

import (
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ctaverna/repolapse/internal/history"
)

// Keyword is a word, or a pair of words, from the subjects of the commits of
// one person, printed in the page at an interval.
type Keyword struct {
	Interval int
	// Where is the shaft: a lane in the authors view, a group in the sediments view.
	Where  int
	Person int
	Text   string
	Score  float64
}

// MarshalJSON writes a keyword as an array: interval, shaft, person, text, score.
func (k Keyword) MarshalJSON() ([]byte, error) {
	return marshalArray(k.Interval, k.Where, k.Person, k.Text, math.Round(k.Score*10)/10)
}

// marshalArray writes values as a JSON array.
func marshalArray(values ...any) ([]byte, error) { return json.Marshal(values) }

// The lists of words that are not keywords: one for English and one for
// Italian, each with the general words and those of commit messages.
var (
	//go:embed stopwords_en.txt
	stopwordsEnglish string
	//go:embed stopwords_it.txt
	stopwordsItalian string
)

// The rules of the keywords (R4.5, R5.8, R6).
const (
	// A word counts more in a prefix (area: or fix(area):) than in the text.
	prefixWeight   = 2.2
	camelWeight    = 1.35
	pairWeight     = 1.25
	plainWeight    = 1.0
	minWordRunes   = 3
	maxWordRunes   = 26
	maxPairRunes   = 21
	maxScopeRunes  = 60
	idfBias        = 0.6
	frequencyPower = 0.8
	// rareFactor is the share of the score of a word that only one commit has.
	rareFactor = 0.55

	// A stretch of work of one person gives words from commits less than
	// authorsSpread intervals apart; of the sediments, sedimentsSpread.
	authorsSpread   = 6
	sedimentsSpread = 4
	// recentWords is how many of the last words of a person are looked at for the same word.
	authorsRecent   = 8
	sedimentsRecent = 5
	// noRepeat is how many of the last words of a person cannot be chosen again.
	noRepeat = 2
	// The score of a word is lowered, once for each of the recent words that shares a
	// word with it: the last four more than the others.
	nearRepeat = 0.12
	farRepeat  = 0.35
	// sedimentsRepeat is the factor of a word that one of the last five has.
	sedimentsRepeat = 0.15

	// The most keywords in a shaft and in all of them within the reach of an interval (R4.5).
	perShaft  = 4
	perWindow = 14
	// windowSize is the window of intervals the limits are for, and minGap the distance
	// between two keywords in one shaft.
	windowSize = 40
	minGap     = 4

	// sedimentsPerSecond is the keywords fired in a second of the sediments view.
	sedimentsPerSecond = 1.7
	// The keywords of the sediments view are spaced in the time of the show: at most three in
	// 0.8 seconds, none for the same shaft within 1.3 seconds, the same text within 5.
	slotNear       = 0.8
	slotMax        = 3
	shaftSeconds   = 1.3
	repeatedSecond = 5.0
	// scoreUnit is what scores are quantized to for comparing them, so that a difference of the last bit
	// on another machine cannot change the order.
	scoreUnit = 1e6
)

// fileExtensions are the endings that make a word a name of a file.
const fileExtensions = "md|txt|rst|html|htm|css|scss|js|jsx|mjs|ts|tsx|json|yml|yaml|toml|xml|c|h|cc|cpp|hpp|cs|go|rs|rb|py|pl|pm|php|java|asc|adoc|xhtml|erb|gemspec|kt|swift|" +
	"sh|bat|ps1|sql|tcl|lua|lock|mod|sum|ini|cfg|conf|csv|tsv|pdf|png|jpg|jpeg|gif|svg|docx|xlsx|pptx|zip|gz|tar"

var (
	urlPattern     = regexp.MustCompile(`https?://\S+`)
	issuePattern   = regexp.MustCompile(`\(?(PR )?#\d+\)?`)
	skipPattern    = regexp.MustCompile(`(?i)^\s*(merge|initial commit|revert)\b`)
	prefixPattern  = regexp.MustCompile(`(?i)^\s*(?:(?:feat|fix|docs?|chore|refactor|test|perf|style|build|ci)\(([^)]{2,60})\)!?|([\p{L}\p{N}_./-]{3,34}))\s*:\s`)
	splitPattern   = regexp.MustCompile(`[,;:()\[\]"“”?!]|\.\s|\s[-–—]+\s|->`)
	elisionPattern = regexp.MustCompile(`(^|[^\p{L}\p{N}_])[\p{L}\p{N}_]{1,5}['’]`)
	areaSeparator  = regexp.MustCompile(`[,\s]+`)

	notWord = regexp.MustCompile(`^[\d.,_/vx-]+[\p{L}\p{N}_]?$|^[0-9a-f]{7,40}$|^\d`)
	notName = regexp.MustCompile(`@.*\.|\.(` + fileExtensions + `)$`)
)

// vocabulary knows which words are left out, and keeps the spellings of each word.
type vocabulary struct {
	stop  map[string]bool // never used, nor in a pair
	pairs map[string]bool // general nouns: used only in a pair with a word that is not general
	names map[string]bool
	forms map[string]*spellings
}

// spellings counts how often a word was written each way. The most common
// one is shown, the first one met when two are equal.
type spellings struct {
	order  []string
	counts map[string]int
}

func newVocabulary(authors []string) *vocabulary {
	v := &vocabulary{stop: map[string]bool{}, pairs: map[string]bool{}, names: map[string]bool{}, forms: map[string]*spellings{}}
	for _, list := range []string{stopwordsEnglish, stopwordsItalian} {
		group := v.stop // the lists start with the words that are never used
		for _, line := range strings.Split(list, "\n") {
			line = strings.TrimSpace(line)
			switch {
			case line == "# group: never":
				group = v.stop
			case line == "# group: pairs":
				group = v.pairs
			case strings.HasPrefix(line, "#"):
			default:
				for _, w := range strings.Fields(line) {
					group[w] = true
				}
			}
		}
	}
	for _, a := range authors {
		for _, w := range strings.FieldsFunc(strings.ToLower(a), func(r rune) bool { return !isWordRune(r) }) {
			if utf8.RuneCountInString(w) > 2 {
				v.names[w] = true
			}
		}
	}
	return v
}

func (v *vocabulary) see(lower, written string) {
	s := v.forms[lower]
	if s == nil {
		s = &spellings{counts: map[string]int{}}
		v.forms[lower] = s
	}
	if s.counts[written] == 0 {
		s.order = append(s.order, written)
	}
	s.counts[written]++
}

// written is the spelling to show for a word.
func (v *vocabulary) written(lower string) string {
	s := v.forms[lower]
	if s == nil {
		return lower
	}
	best := s.order[0]
	for _, w := range s.order {
		if s.counts[w] > s.counts[best] {
			best = w
		}
	}
	return best
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// isAlnum is a letter or a digit: a word character that is not the underscore.
func isAlnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// What a word can be in a keyword.
const (
	never   = iota // nothing: a general word, a name of an author, a number, a hash, an address, a file name
	general        // a general noun: only with a word that is not general, in a pair
	usable         // a word of its own
)

// classify says what a word can be: not a common word, not part of a name of an author, not a
// number, a hash, an address or a file name, and not too short or long. A general noun
// is used only in a pair.
func (v *vocabulary) classify(w string) int {
	l := strings.ToLower(w)
	n := utf8.RuneCountInString(l)
	if v.stop[l] || v.names[l] || n <= 2 || n > maxWordRunes || notWord.MatchString(l) || notName.MatchString(l) {
		return never
	}
	if strings.IndexFunc(l, unicode.IsLetter) < 0 {
		return never
	}
	if v.pairs[l] {
		return general
	}
	return usable
}

// good tells whether a word can be a keyword of its own.
func (v *vocabulary) good(w string) bool { return v.classify(w) == usable }

// termsOf finds the words and the pairs of words of a subject, as written, with
// the weight each has there: the area of a prefix counts most, then words with capitals or hyphens, then pairs.
// A merge, an initial commit and a revert have none. Addresses and numbers of issues are
// cleaned away first.
func (v *vocabulary) termsOf(subject string) map[string]float64 {
	m := urlPattern.ReplaceAllString(subject, " ")
	m = issuePattern.ReplaceAllString(m, " ")
	if skipPattern.MatchString(m) {
		return nil
	}
	terms := map[string]float64{}
	if q := prefixPattern.FindStringSubmatchIndex(m); q != nil {
		area := ""
		switch {
		case q[2] >= 0: // fix(area):
			area = m[q[2]:q[3]]
		case q[4] >= 0: // area:
			area = m[q[4]:q[5]]
		}
		for _, s := range areaSeparator.Split(area, -1) {
			s = s[strings.LastIndex(s, "/")+1:]
			if v.good(s) {
				l := strings.ToLower(s)
				terms[l] = prefixWeight
				v.see(l, s)
			}
		}
		m = m[q[1]:]
	}
	for _, part := range splitPattern.Split(m, -1) {
		part = elisionPattern.ReplaceAllString(part, "$1 ")
		v.tokens(part, terms)
	}
	return terms
}

// tokens adds the words of a piece of text, and the pairs of words that are next to each other.
func (v *vocabulary) tokens(text string, terms map[string]float64) {
	runes := []rune(text)
	prev := ""
	prevClass := never
	prevEnd := -1
	for i := 0; i < len(runes); {
		if !isAlnum(runes[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(runes) && (isWordRune(runes[j]) || runes[j] == '.' || runes[j] == '@' || runes[j] == '+' || runes[j] == '-') {
			j++
		}
		for j > i+1 && !isAlnum(runes[j-1]) {
			j--
		}
		word := string(runes[i:j])
		start := i
		i = j
		class := v.classify(word)
		if class == never {
			prev = ""
			continue
		}
		lower := strings.ToLower(word)
		if class == usable {
			v.see(lower, word)
			weight := plainWeight
			if tail := word[utf8.RuneLen(runes[start]):]; tail != strings.ToLower(tail) || strings.Contains(word, "-") {
				weight = camelWeight
			}
			terms[lower] = max(terms[lower], weight)
		}
		// A pair has at least one word that is not general: two general nouns say nothing.
		if prev != "" && (class == usable || prevClass == usable) && start-prevEnd <= 1 &&
			utf8.RuneCountInString(prev)+utf8.RuneCountInString(word) <= maxPairRunes {
			pair := strings.ToLower(prev + " " + word)
			v.see(pair, prev+" "+word)
			terms[pair] = max(terms[pair], pairWeight)
		}
		prev, prevClass, prevEnd = word, class, j
	}
}

// commitWords holds the words of one commit.
type commitWords struct {
	interval, person int
	terms            map[string]float64
}

// wordStats are the numbers a score needs: the commits and, for each word, those that have it.
type wordStats struct {
	commits int
	df      map[string]int
}

// score is how much a word says about a stretch of work: its weight there against how common it is in all
// the history. A word that one commit only has counts less.
func (s wordStats) score(word string, weight float64) float64 {
	idf := float64(math.Log(float64(s.commits)/float64(s.df[word]))) + idfBias
	v := float64(float64(math.Pow(weight, frequencyPower)) * idf)
	if s.df[word] < 2 {
		v = float64(v * rareFactor)
	}
	return v
}

// quantized is a score as a whole number, for comparing.
func quantized(score float64) int64 { return int64(math.Round(score * scoreUnit)) }

// wordsOf extracts the words of every commit, with the numbers of the history.
func wordsOf(h *history.History, tl Timeline, people People) ([]commitWords, wordStats, *vocabulary) {
	var authors []string
	seen := map[string]bool{}
	for i := range h.Commits {
		if a := cleanText(h.Commits[i].Author); !seen[a] {
			seen[a] = true
			authors = append(authors, a)
		}
	}
	v := newVocabulary(authors)
	stats := wordStats{commits: len(h.Commits), df: map[string]int{}}
	words := make([]commitWords, len(h.Commits))
	for i := range h.Commits {
		terms := v.termsOf(cleanText(h.Commits[i].Subject))
		words[i] = commitWords{tl.Of[i], people.Of[i], terms}
		for w := range terms {
			stats.df[w]++
		}
	}
	return words, stats, v
}

// A run is the commits with words of one person, in order, made while the person has a shaft.
type run []commitWords

// lanesOfPeople finds the lane of each person at each interval, from the spans of the authors view.
func lanesOfPeople(a *Authors) map[[2]int]int {
	lanes := map[[2]int]int{}
	for l, lane := range a.Lanes {
		for _, s := range lane.Spans {
			if s[2] < 0 {
				continue
			}
			for b := s[0]; b <= s[1]; b++ {
				lanes[[2]int{s[2], b}] = l
			}
		}
	}
	return lanes
}

// groups cuts a run in groups of commits that start less than spread intervals apart.
func (r run) groups(spread int) []run {
	var groups []run
	for _, c := range r {
		if n := len(groups); n > 0 && c.interval-groups[n-1][0].interval < spread {
			groups[n-1] = append(groups[n-1], c)
		} else {
			groups = append(groups, run{c})
		}
	}
	return groups
}

// weights add up the weight of each word in a group of commits.
func (r run) weights() map[string]float64 {
	sum := map[string]float64{}
	for _, c := range r {
		for w, x := range c.terms {
			sum[w] += x
		}
	}
	return sum
}

// ranked lists the words by score, the best first.
func ranked(weights map[string]float64, score func(string) float64) []string {
	scores := make(map[string]int64, len(weights))
	list := make([]string, 0, len(weights))
	for w := range weights {
		list = append(list, w)
		scores[w] = quantized(score(w))
	}
	sort.Slice(list, func(i, j int) bool {
		if scores[list[i]] != scores[list[j]] {
			return scores[list[i]] > scores[list[j]]
		}
		return list[i] < list[j]
	})
	return list
}

// sharesWord tells whether two words, or pairs, have a word in common.
func sharesWord(a, b string) bool {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '-' })
	}
	for _, x := range split(a) {
		for _, y := range split(b) {
			if x == y {
				return true
			}
		}
	}
	return false
}

// authorsKeywords chooses the words printed in the shafts: for each stretch of work of a
// person in a shaft, one word, two for a long one, three for a longer. At most 4 for a shaft and
// 14 in all within 40 intervals.
func authorsKeywords(words []commitWords, stats wordStats, v *vocabulary, a *Authors, count int) []Keyword {
	laneOf := lanesOfPeople(a)
	type owner struct{ lane, person int }
	runs := map[owner]run{}
	for _, c := range words {
		if len(c.terms) == 0 {
			continue
		}
		if l, ok := laneOf[[2]int{c.person, c.interval}]; ok {
			runs[owner{l, c.person}] = append(runs[owner{l, c.person}], c)
		}
	}
	owners := make([]owner, 0, len(runs))
	for o := range runs {
		owners = append(owners, o)
	}
	sort.Slice(owners, func(i, j int) bool {
		return owners[i].lane < owners[j].lane || owners[i].lane == owners[j].lane && owners[i].person < owners[j].person
	})

	var all []Keyword
	for _, o := range owners {
		var recent []string
		for _, g := range runs[o].groups(authorsSpread) {
			weights := g.weights()
			score := func(w string) float64 {
				s := stats.score(w, weights[w])
				last := recent[max(0, len(recent)-authorsRecent):]
				for i := range last {
					r := last[len(last)-1-i]
					if r == w || sharesWord(r, w) {
						if i < 4 {
							s = float64(s * nearRepeat)
						} else {
							s = float64(s * farRepeat)
						}
					}
				}
				return s
			}
			var picked []string
			for _, w := range ranked(weights, score) {
				overlap := repeated(w, recent)
				for _, p := range picked {
					overlap = overlap || sharesWord(w, p)
				}
				if overlap {
					continue
				}
				picked = append(picked, w)
				if len(picked) == 1+b2i(len(g) >= 4)+b2i(len(g) >= 12) {
					break
				}
			}
			for i, w := range picked {
				all = append(all, Keyword{min(count-1, g[0].interval+i*2), o.lane, o.person, v.written(w), score(w)})
				recent = append(recent, w)
			}
		}
	}
	return limitKeywords(all)
}

// repeated tells whether a word is one of the last that a person had: it does not come back at once.
func repeated(w string, recent []string) bool {
	for _, r := range recent[max(0, len(recent)-noRepeat):] {
		if r == w {
			return true
		}
	}
	return false
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// limitKeywords keeps the best keywords that respect the limits: at most four
// for a shaft and fourteen for all of them in any 40 intervals, and in a shaft
// at least four intervals apart.
func limitKeywords(all []Keyword) []Keyword {
	sort.Slice(all, func(i, j int) bool { return keywordBefore(all[i], all[j]) })
	kept := []Keyword{}
	for _, k := range all {
		everywhere := []int{k.Interval}
		inShaft := []int{k.Interval}
		apart := true
		for _, o := range kept {
			d := o.Interval - k.Interval
			if d <= -windowSize || d >= windowSize {
				continue
			}
			everywhere = append(everywhere, o.Interval)
			if o.Where == k.Where {
				inShaft = append(inShaft, o.Interval)
				apart = apart && (d >= minGap || d <= -minGap)
			}
		}
		if apart && holds(inShaft, k.Interval, perShaft) && holds(everywhere, k.Interval, perWindow) {
			kept = append(kept, k)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return placeBefore(kept[i], kept[j]) })
	return kept
}

// holds tells whether no window of 40 intervals that has the interval holds more than limit of the intervals.
func holds(intervals []int, at, limit int) bool {
	sort.Ints(intervals)
	for i := 0; i+limit < len(intervals); i++ {
		first, last := intervals[i], intervals[i+limit]
		if last-first < windowSize && first <= at && at <= last {
			return false
		}
	}
	return true
}

// keywordBefore orders keywords by score, the best first, then by place.
func keywordBefore(a, b Keyword) bool {
	if qa, qb := quantized(a.Score), quantized(b.Score); qa != qb {
		return qa > qb
	}
	return placeBefore(a, b)
}

// placeBefore orders keywords by interval, shaft, person and text.
func placeBefore(a, b Keyword) bool {
	if a.Interval != b.Interval {
		return a.Interval < b.Interval
	}
	if a.Where != b.Where {
		return a.Where < b.Where
	}
	if a.Person != b.Person {
		return a.Person < b.Person
	}
	return a.Text < b.Text
}

// sedimentsKeywords chooses the words fired with the changes: for each stretch of work of a person,
// the two best words, with the group of folders where the changes of that person went, in all
// about 1.7 for each second of the show, and not too many together.
func sedimentsKeywords(h *history.History, words []commitWords, stats wordStats, v *vocabulary, a *Authors, s *Sediments,
	groupOf map[string]int, seconds float64) []Keyword {
	laneOf := lanesOfPeople(a)
	runs := map[int]run{}
	byPerson := map[int][]int{} // person -> commits, to look for the changes of a word
	for i, c := range words {
		byPerson[c.person] = append(byPerson[c.person], i)
		if _, ok := laneOf[[2]int{c.person, c.interval}]; ok && len(c.terms) > 0 {
			runs[c.person] = append(runs[c.person], c)
		}
	}
	people := make([]int, 0, len(runs))
	for p := range runs {
		people = append(people, p)
	}
	sort.Ints(people)

	type candidate struct {
		score    int64
		interval int
		person   int
		group    int
		text     string
	}
	var candidates []candidate
	for _, p := range people {
		var recent []string
		list := runs[p]
		for i := 0; i < len(list); {
			j := i
			for j < len(list) && list[j].interval-list[i].interval < sedimentsSpread {
				j++
			}
			weights := list[i:j].weights()
			score := func(w string) float64 {
				x := stats.score(w, weights[w])
				last := recent[max(0, len(recent)-sedimentsRecent):]
				for _, r := range last {
					if r == w || sharesWord(r, w) {
						return float64(x * sedimentsRepeat)
					}
				}
				return x
			}
			var best []string
			for _, w := range ranked(weights, score) {
				if !repeated(w, recent) {
					best = append(best, w)
				}
			}
			for _, w := range best[:min(2, len(best))] {
				first, group, ok := whereChanged(h, words, byPerson[p], w, list[i].interval, list[j-1].interval, groupOf)
				if ok {
					candidates = append(candidates, candidate{quantized(math.Round(score(w)*100) / 100), first, p, group, v.written(w)})
					recent = append(recent, w)
				}
			}
			i = j
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		x, y := candidates[i], candidates[j]
		switch {
		case x.score != y.score:
			return x.score > y.score
		case x.interval != y.interval:
			return x.interval < y.interval
		case x.person != y.person:
			return x.person < y.person
		case x.group != y.group:
			return x.group < y.group
		}
		return x.text < y.text
	})

	// The time at which each interval is shown, in seconds of the show.
	at := make([]float64, len(s.Weights))
	total := 0
	for _, w := range s.Weights {
		total += w
	}
	elapsed := 0
	for b, w := range s.Weights {
		at[b] = float64(float64(elapsed) * seconds / float64(total))
		elapsed += w
	}
	kept := []Keyword{}
	var keptAt []float64
	budget := float64(sedimentsPerSecond * seconds)
	for _, c := range candidates {
		if float64(len(kept)) >= budget {
			break
		}
		t := at[c.interval]
		near, sameGroup, sameText := 0, false, false
		for i, k := range kept {
			d := math.Abs(keptAt[i] - t)
			if d < slotNear {
				near++
			}
			sameGroup = sameGroup || k.Where == c.group && d < shaftSeconds
			sameText = sameText || k.Text == c.text && d < repeatedSecond
		}
		if near < slotMax && !sameGroup && !sameText {
			kept = append(kept, Keyword{c.interval, c.group, c.person, c.text, float64(c.score) / scoreUnit})
			keptAt = append(keptAt, t)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return placeBefore(kept[i], kept[j]) })
	return kept
}

// whereChanged finds, among the commits of a person between two intervals that have a word,
// the first interval and the group of folders that most of their changed files are in.
func whereChanged(h *history.History, words []commitWords, commits []int, word string, from, to int, groupOf map[string]int) (first, group int, ok bool) {
	counts := map[int]int{}
	var order []int
	first = -1
	for _, i := range commits {
		c := words[i]
		if c.interval < from || c.interval > to {
			continue
		}
		if _, has := c.terms[word]; !has {
			continue
		}
		if first < 0 {
			first = c.interval
		}
		for _, ch := range h.Commits[i].Changes {
			g, kept := groupOf[ch.Path]
			if !kept || ch.Status == 'D' {
				continue
			}
			if counts[g] == 0 {
				order = append(order, g)
			}
			counts[g]++
		}
	}
	best := -1
	for _, g := range order {
		if best < 0 || counts[g] > counts[best] {
			best = g
		}
	}
	return first, best, best >= 0
}
