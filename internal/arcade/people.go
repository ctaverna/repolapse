package arcade

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ctaverna/repolapse/internal/history"
)

// unknownPerson is the name of an author whose name is empty once cleaned.
const unknownPerson = "(unknown)"

// People are the authors of a history, one entry for each person.
type People struct {
	// Names are the names to show, the most active person first. Equal
	// numbers of commits are ordered by name.
	Names []string
	// Commits is the number of commits of each person.
	Commits []int
	// Of is the person of each commit, in replay order: an index in Names.
	Of []int
}

// NewPeople finds the people of a history.
//
// Two spellings of a name that differ only by case, by spaces or by a single
// initial between two names are one person, called by the spelling with the
// most commits. Any other case is for .mailmap, which the history already
// honours. This is for the arcade only: stats and the replay do not change.
func NewPeople(commits []history.Commit) People {
	type spelling struct {
		name    string
		commits int
	}
	byKey := map[string]map[string]int{} // key -> spelling -> commits
	keyOf := make([]string, len(commits))
	nameOf := make([]string, len(commits))
	for i := range commits {
		name := cleanText(commits[i].Author)
		if name == "" {
			name = unknownPerson
		}
		key := personKey(name)
		if byKey[key] == nil {
			byKey[key] = map[string]int{}
		}
		byKey[key][name]++
		keyOf[i], nameOf[i] = key, name
	}

	// The name of each person: the spelling with the most commits, then the first in order.
	shown := make(map[string]string, len(byKey))
	total := make(map[string]int, len(byKey))
	for key, spellings := range byKey {
		best := spelling{}
		for name, n := range spellings {
			total[key] += n
			if n > best.commits || n == best.commits && name < best.name {
				best = spelling{name, n}
			}
		}
		shown[key] = best.name
	}

	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if total[keys[i]] != total[keys[j]] {
			return total[keys[i]] > total[keys[j]]
		}
		if shown[keys[i]] != shown[keys[j]] {
			return shown[keys[i]] < shown[keys[j]]
		}
		return keys[i] < keys[j]
	})

	p := People{Of: make([]int, len(commits))}
	index := make(map[string]int, len(keys))
	for i, key := range keys {
		index[key] = i
		p.Names = append(p.Names, shown[key])
		p.Commits = append(p.Commits, total[key])
	}
	for i := range commits {
		p.Of[i] = index[keyOf[i]]
	}
	return p
}

// personKey is what two spellings of a name share when they are one person:
// the name in lower case, with a single initial between two names left out,
// and with no spaces.
func personKey(name string) string {
	words := strings.Fields(strings.ToLower(name))
	var kept []string
	for i, w := range words {
		if i > 0 && i < len(words)-1 && isInitial(w) {
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, "")
}

// isInitial tells whether a word is one letter, with or without a full stop.
func isInitial(w string) bool {
	w = strings.TrimSuffix(w, ".")
	r, size := utf8.DecodeRuneInString(w)
	return size == len(w) && size > 0 && unicode.IsLetter(r)
}

// cleanText makes a name or a subject safe to show: control characters and
// the marks that change the direction of the text are removed, as the
// terminal does, and every kind of line break becomes a space.
func cleanText(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' || r == '\u0085':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s))
}

// Find gives the person that a name belongs to, or -1. The name is matched as the replay does: the
// whole name of an author as the history spells it, in any case, with no spaces around. Any spelling
// of the person counts, since the spellings that are joined are one person.
func (p People) Find(commits []history.Commit, name string) int {
	want := strings.TrimSpace(name)
	for i := range commits {
		a := commits[i].Author
		if strings.EqualFold(strings.TrimSpace(a), want) || strings.EqualFold(cleanText(a), cleanText(want)) {
			return p.Of[i]
		}
	}
	return -1
}
