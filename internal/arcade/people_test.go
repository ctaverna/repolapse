package arcade

import (
	"reflect"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

func authored(names ...string) []history.Commit {
	commits := make([]history.Commit, len(names))
	for i, n := range names {
		commits[i].Author = n
	}
	return commits
}

func TestSpellingsOfOneNameAreOnePerson(t *testing.T) {
	for _, c := range []struct {
		name    string
		authors []string
		want    []string
	}{
		{"case", []string{"Ada Lovelace", "ada lovelace", "ADA LOVELACE", "ada lovelace"}, []string{"ada lovelace"}},
		{"spaces", []string{"Anne Marie Roy", "AnneMarie Roy", "Anne Marie Roy"}, []string{"Anne Marie Roy"}},
		{"an initial between two names", []string{"Alan Turing", "Alan M. Turing", "Alan M Turing", "Alan Turing"}, []string{"Alan Turing"}},
		{"a whole middle name is another person", []string{"Alan Mathison Turing", "Alan Turing"}, []string{"Alan Mathison Turing", "Alan Turing"}},
		{"the most commits give the name", []string{"b b", "B B", "B B"}, []string{"B B"}},
		{"a tie goes to the smaller spelling", []string{"zed zoe", "Zed Zoe", "Abe Ito", "abe ito"}, []string{"Abe Ito", "Zed Zoe"}},
	} {
		got := NewPeople(authored(c.authors...))
		if !reflect.DeepEqual(got.Names, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got.Names, c.want)
		}
	}
}

func TestDifferentNamesStayApart(t *testing.T) {
	// An initial at the start or the end is not "between two names"; a different
	// letter is a different person; two names are not one by being near.
	got := NewPeople(authored("J. Smith", "Smith", "John Smith", "John Q Smith", "John R Smith", "Jon Smith"))
	if len(got.Names) != 4 {
		t.Fatalf("%d people from %q, want 4: John Q and R Smith are John Smith, the others stay apart", len(got.Names), got.Names)
	}
	same := got.Of[2] == got.Of[3] && got.Of[3] == got.Of[4]
	if !same {
		t.Errorf("John Smith, John Q Smith and John R Smith are %v, want one person", got.Of[2:5])
	}
	if got.Of[0] == got.Of[1] || got.Of[0] == got.Of[2] || got.Of[5] == got.Of[2] {
		t.Errorf("J. Smith, Smith, John Smith and Jon Smith are %v, want four", got.Of)
	}
}

func TestPeopleAreRankedByCommits(t *testing.T) {
	p := NewPeople(authored("c", "a", "b", "b", "c", "c", "a"))
	if want := []string{"c", "a", "b"}; !reflect.DeepEqual(p.Names, want) {
		t.Errorf("names %q, want %q (c has 3 commits, a 2, b 2: ties by name)", p.Names, want)
	}
	if want := []int{3, 2, 2}; !reflect.DeepEqual(p.Commits, want) {
		t.Errorf("commits %v, want %v", p.Commits, want)
	}
	if want := []int{0, 1, 2, 2, 0, 0, 1}; !reflect.DeepEqual(p.Of, want) {
		t.Errorf("person of each commit %v, want %v", p.Of, want)
	}
}

func TestNamesAreCleaned(t *testing.T) {
	p := NewPeople(authored("Eve\u202e Mallory\x00", "\u200f\n", "Eve Mallory"))
	if want := []string{"Eve Mallory", "(unknown)"}; !reflect.DeepEqual(p.Names, want) {
		t.Errorf("names %q, want %q: the direction mark and the control character go, an empty name is unknown", p.Names, want)
	}
	if got := cleanText("line\u2028two\tthree\r\n\x1b[31mred\ufffe\u202a"); got != "line two three  [31mred\ufffe" {
		t.Errorf("cleanText gave %q", got)
	}
}
