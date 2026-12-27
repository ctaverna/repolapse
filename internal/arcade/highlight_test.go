package arcade

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

// crowd is 20 people who all work all the time, so that only 13 can have a shaft, and one person
// with few commits that the others would push out.
func crowd() []history.Commit {
	var commits []history.Commit
	for person := 0; person < 20; person++ {
		for k := 0; k < 40; k++ {
			commits = append(commits, atInterval(fmt.Sprintf("Busy %02d", person), 20+k*3+person%3))
		}
	}
	commits = append(commits, atInterval("Quiet Quentin", 60), atInterval("Quiet Quentin", 61))
	return commits
}

func buildHighlight(t *testing.T, name string, commits []history.Commit) *Data {
	t.Helper()
	commits = append([]history.Commit(nil), commits...)
	sort.SliceStable(commits, func(i, j int) bool { return commits[i].CTime < commits[j].CTime })
	first, last := ends(len(commits) + 2)
	h := &history.History{Commits: append(append([]history.Commit{first}, commits...), last)}
	d, err := BuildWith(h, "test", Options{Length: autoLength, Highlight: name})
	if err != nil {
		t.Fatal(err)
	}
	checkData(t, h, d)
	return d
}

func TestTheHighlightedPersonAlwaysHasAShaft(t *testing.T) {
	plain := buildHighlight(t, "", crowd())
	if laneOf(plain, "Quiet Quentin", 60) >= 0 {
		t.Skip("the person has a shaft without the highlight: the test does not show the point")
	}
	if plain.Highlight != -1 {
		t.Errorf("highlight %d with none asked for", plain.Highlight)
	}
	d := buildHighlight(t, "quiet quentin", crowd())
	if d.Highlight != personIndex(d, "Quiet Quentin") || d.Highlight < 0 {
		t.Errorf("highlight %d, the person is %d", d.Highlight, personIndex(d, "Quiet Quentin"))
	}
	for _, interval := range []int{60, 61} {
		if laneOf(d, "Quiet Quentin", interval) < 0 {
			t.Errorf("the highlighted person has no shaft at interval %d", interval)
		}
	}
	if len(d.Authors.Lanes) > maxLanes+1 {
		t.Errorf("%d lanes", len(d.Authors.Lanes))
	}
	if d.Authors.Shown < 13 || d.Authors.Shown > 14 {
		t.Errorf("%d people with a shaft", d.Authors.Shown)
	}
}

func TestAPersonWithOneCommitHasAShaftWhenHighlighted(t *testing.T) {
	commits := crowd()
	commits = append(commits, atInterval("One Commit", 90))
	if d := buildHighlight(t, "", commits); laneOf(d, "One Commit", 90) >= 0 {
		t.Skip("shown without the highlight")
	}
	if d := buildHighlight(t, "One Commit", commits); laneOf(d, "One Commit", 90) < 0 {
		t.Error("a person with one commit has no shaft when highlighted")
	}
}

func TestTheHighlightChangesNothingButTheShafts(t *testing.T) {
	plain := buildHighlight(t, "", crowd())
	lit := buildHighlight(t, "Quiet Quentin", crowd())
	if lit.Seconds != plain.Seconds || lit.Commits != plain.Commits || lit.Size != plain.Size || !reflect.DeepEqual(lit.Counts, plain.Counts) {
		t.Error("the length or the commits changed")
	}
	if !reflect.DeepEqual(lit.Sediments, plain.Sediments) {
		t.Error("the sediments changed")
	}
	if !reflect.DeepEqual(lit.People, plain.People) || !reflect.DeepEqual(lit.Captions, plain.Captions) {
		t.Error("the people or the captions changed")
	}
	// With few people everyone has a lane, and the shafts do not change at all.
	few := []history.Commit{atInterval("Ada", 10), atInterval("Ada", 11), atInterval("Bo", 20), atInterval("Bo", 21), atInterval("Bo", 22)}
	a, b := buildHighlight(t, "", few), buildHighlight(t, "bo", few)
	if !reflect.DeepEqual(a.Authors, b.Authors) {
		t.Error("with few people the shafts changed")
	}
}

func TestTheHighlightMatchesAnySpellingOfTheName(t *testing.T) {
	commits := []history.Commit{atInterval("Ada Byron", 10), atInterval("ada byron", 11), atInterval("Ada Q. Byron", 12), atInterval("Bo", 14)}
	for _, name := range []string{"Ada Byron", "ADA BYRON", " ada byron ", "Ada Q. Byron"} {
		d := buildHighlight(t, name, commits)
		if d.Highlight < 0 || d.People[d.Highlight] != "Ada Byron" {
			t.Errorf("%q: highlight %d of %q", name, d.Highlight, d.People)
		}
	}
	if d := buildHighlight(t, "Bo", commits); d.People[d.Highlight] != "Bo" {
		t.Errorf("highlight %d", d.Highlight)
	}
}

func TestAnUnknownNameIsAnError(t *testing.T) {
	h := &history.History{Commits: []history.Commit{atInterval("Ada", 1)}}
	_, err := BuildWith(h, "x", Options{Length: autoLength, Highlight: "Nobody"})
	var unknown *UnknownAuthorError
	if !errors.As(err, &unknown) || unknown.Name != "Nobody" || err.Error() != `no author named "Nobody"` {
		t.Errorf("error %v", err)
	}
}
