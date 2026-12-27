package arcade

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

// ErrNoCommits is what Build returns for a history with no commit.
var ErrNoCommits = errors.New("the history has no commit")

// UnknownAuthorError is what Build returns for a highlight that no author has: the message is that of the replay.
type UnknownAuthorError struct{ Name string }

func (e *UnknownAuthorError) Error() string { return fmt.Sprintf("no author named %q", e.Name) }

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
	// Seconds is the length of the show at speed 1x that the page is made with, and AutoSeconds the
	// one that --duration auto gives.
	Seconds     float64 `json:"seconds"`
	AutoSeconds float64 `json:"autoSeconds"`
	// Hidden are the names of the parts that are off when the page starts (--hud and --scenery).
	Hidden []string `json:"hidden"`
	// People are the names of the people, the most active first.
	People []string `json:"people"`
	// Counts holds the commits of each interval. Captions holds, for each
	// interval, the person and the subject of its largest commit; a person of
	// -1 is no caption.
	Counts   []int     `json:"counts"`
	Captions []Caption `json:"captions"`

	// Highlight is the person who stays in colour, or -1.
	Highlight int `json:"highlight"`

	Authors   Authors   `json:"authors"`
	Sediments Sediments `json:"sediments"`
}

// Options are what the data depends on besides the history.
type Options struct {
	// Length is the length of the show at speed 1x.
	Length Length
	// Highlight is the name of a person who stays in colour while the others are grey, in both
	// views. Empty is no highlight.
	Highlight string
	// Hidden are the parts that are off when the page starts, by the names of PanelNames and SceneryNames.
	Hidden []string
}

// Build makes the data of a history, with the length that was asked for.
func Build(h *history.History, name string, length Length) (*Data, error) {
	return BuildWith(h, name, Options{Length: length})
}

// BuildWith makes the data of a history.
func BuildWith(h *history.History, name string, opts Options) (*Data, error) {
	if len(h.Commits) == 0 {
		return nil, ErrNoCommits
	}
	length := opts.Length
	tl := Cut(h.Commits)
	people := NewPeople(h.Commits)
	highlight := -1
	if opts.Highlight != "" {
		if highlight = people.Find(h.Commits, opts.Highlight); highlight < 0 {
			return nil, &UnknownAuthorError{Name: opts.Highlight}
		}
	}
	d := &Data{
		Name:        cleanText(name),
		Commits:     len(h.Commits),
		First:       tl.First,
		Size:        tl.Size,
		Seconds:     length.Resolve(tl.Count, len(h.Commits)),
		AutoSeconds: Length{Auto: true}.Resolve(tl.Count, len(h.Commits)),
		Hidden:      append([]string{}, opts.Hidden...),
		People:      people.Names,
		Counts:      make([]int, tl.Count),
		Captions:    captionsOf(h, tl, people),
		Highlight:   highlight,
	}
	for _, b := range tl.Of {
		d.Counts[b]++
	}
	d.Authors = buildAuthors(h, tl, people, highlight)
	var groupOf map[string]int
	d.Sediments, groupOf = buildSediments(h, tl, people)
	words, stats, vocab := wordsOf(h, tl, people)
	d.Authors.Keywords = authorsKeywords(words, stats, vocab, &d.Authors, tl.Count)
	d.Sediments.Candidates = sedimentsCandidates(h, words, stats, vocab, &d.Authors, groupOf)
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
