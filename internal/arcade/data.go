package arcade

import (
	"errors"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

// ErrNoCommits is what Build returns for a history with no commit.
var ErrNoCommits = errors.New("the history has no commit")

// Data is everything the page needs to draw and play a history. It holds
// plain values only and is written as JSON.
type Data struct {
	// Name is the name of the repository, Commits the number of commits.
	Name    string `json:"name"`
	Commits int    `json:"commits"`
	// First is the time, in Unix seconds, at which the first interval begins,
	// and Size the length of an interval in seconds.
	First int64  `json:"first"`
	Size  uint64 `json:"size"`
	// Seconds is the length of the show at speed 1x.
	Seconds float64 `json:"seconds"`
	// People are the names of the people, the most active first.
	People []string `json:"people"`
	// Counts holds the commits of each interval. Captions holds, for each
	// interval, the person and the subject of its largest commit; a person of
	// -1 is no caption.
	Counts   []int     `json:"counts"`
	Captions []Caption `json:"captions"`

	Authors   Authors   `json:"authors"`
	Sediments Sediments `json:"sediments"`
}

// Build makes the data of a history, with the length that was asked for.
func Build(h *history.History, name string, length Length) (*Data, error) {
	if len(h.Commits) == 0 {
		return nil, ErrNoCommits
	}
	tl := Cut(h.Commits)
	people := NewPeople(h.Commits)
	d := &Data{
		Name:     cleanText(name),
		Commits:  len(h.Commits),
		First:    tl.First,
		Size:     tl.Size,
		Seconds:  length.Resolve(tl.Count, len(h.Commits)),
		People:   people.Names,
		Counts:   make([]int, tl.Count),
		Captions: captionsOf(h, tl, people),
	}
	for _, b := range tl.Of {
		d.Counts[b]++
	}
	d.Authors = buildAuthors(h, tl, people)
	var groupOf map[string]int
	d.Sediments, groupOf = buildSediments(h, tl, people)
	words, stats, vocab := wordsOf(h, tl, people)
	d.Authors.Keywords = authorsKeywords(words, stats, vocab, &d.Authors, tl.Count)
	d.Sediments.Keywords = sedimentsKeywords(h, words, stats, vocab, &d.Authors, &d.Sediments, groupOf, d.Seconds)
	return d, nil
}

// Caption is the person and the subject of the commit that best tells what an
// interval was about: the one that changed the most files, a merge excepted.
type Caption struct {
	Person  int
	Subject string
}

// MarshalJSON writes a caption as an array: person, subject.
func (c Caption) MarshalJSON() ([]byte, error) {
	return marshalArray(c.Person, c.Subject)
}

func captionsOf(h *history.History, tl Timeline, people People) []Caption {
	captions := make([]Caption, tl.Count)
	size := make([]int, tl.Count)
	for b := range captions {
		captions[b].Person = -1
	}
	for i := range h.Commits {
		c := &h.Commits[i]
		b := tl.Of[i]
		if len(c.Changes) > size[b] && !isMerge(c.Subject) {
			size[b] = len(c.Changes)
			captions[b] = Caption{people.Of[i], captionOf(c.Subject)}
		}
	}
	return captions
}

// isMerge tells whether a subject is that of a merge.
func isMerge(subject string) bool {
	return strings.HasPrefix(subject, "Merge")
}
