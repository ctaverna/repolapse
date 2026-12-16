package histfile

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

// secretRepo has names that must not survive anonymizing.
func secretRepo(t *testing.T) *history.History {
	r := testrepo.New(t)
	r.Author("Ada Lovelace")
	for i := 0; i < 5; i++ {
		for j := 0; j < 6; j++ {
			r.Write(fmt.Sprintf("projectzeus/module%d/handler%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("zeus module %d: customer acme", i))
	}
	r.Author("Grace Hopper")
	r.Write("billing/invoice.go", "i")
	r.Write(".env", "secret")
	r.Commit("add billing for acme")
	r.Write("projectzeus/module1/handler1.go", "changed")
	r.Commit("fix")
	r.Remove("projectzeus/module2/handler2.go")
	r.Commit("remove")
	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAnonymizeLeavesNoName(t *testing.T) {
	h := secretRepo(t)
	out := encode(t, Anonymize(h), Meta{Name: AnonymizedName, Anonymized: true}, false)
	for _, word := range []string{"zeus", "acme", "Ada", "Lovelace", "Grace", "Hopper", "billing", "invoice",
		"handler", "module", ".env", ".go", h.Commits[0].Short, "fix", "remove"} {
		if strings.Contains(string(out), word) {
			t.Errorf("the output still holds %q:\n%s", word, out)
		}
	}
	if !strings.Contains(string(out), `"anonymized":true`) {
		t.Errorf("not marked as anonymized")
	}
}

func TestAnonymizeIsStable(t *testing.T) {
	h := secretRepo(t)
	a := encode(t, Anonymize(h), Meta{Name: AnonymizedName}, false)
	b := encode(t, Anonymize(h), Meta{Name: AnonymizedName}, false)
	if !bytes.Equal(a, b) {
		t.Errorf("two runs gave different labels")
	}
}

func TestAnonymizeDoesNotChangeTheInput(t *testing.T) {
	h := secretRepo(t)
	before := encode(t, h, Meta{Name: "x"}, false)
	Anonymize(h)
	if after := encode(t, h, Meta{Name: "x"}, false); !bytes.Equal(before, after) {
		t.Errorf("the input was changed")
	}
}

func TestAuthorLabelsFollowCommitCounts(t *testing.T) {
	h := &history.History{Commits: []history.Commit{
		{Author: "few"}, {Author: "many"}, {Author: "many"}, {Author: "tie"}, {Author: "many"},
	}}
	got := authorLabels(h)
	if got["many"] != "Author 1" || got["few"] != "Author 2" || got["tie"] != "Author 3" {
		t.Errorf("labels %v", got)
	}
}

func TestLabelsKeepTheOrderOfNames(t *testing.T) {
	var names []string
	set := map[string]struct{}{}
	for i := 0; i < 120; i++ {
		n := fmt.Sprintf("n%x", i*7919)
		names = append(names, n)
		set[n] = struct{}{}
	}
	labels := rankLabels(set, "dir")
	sort.Strings(names)
	for i := 1; i < len(names); i++ {
		if labels[names[i-1]] >= labels[names[i]] {
			t.Fatalf("%s (%s) is not before %s (%s)", names[i-1], labels[names[i-1]], names[i], labels[names[i]])
		}
	}
}

var (
	frameLine = regexp.MustCompile(`^(FRAME \d+ COMMIT \d+/\d+ \S+) \S+$`)
	nameLine  = regexp.MustCompile(`^(BUILDING|AUTHOR) [^\t]*(\t.*)$`)
)

// shape is the plain output without names and hashes, and without the order
// of buildings of the same size.
func shape(out string) string {
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if m := frameLine.FindStringSubmatch(l); m != nil {
			lines[i] = m[1]
		} else if m := nameLine.FindStringSubmatch(l); m != nil {
			lines[i] = m[1] + m[2]
		}
	}
	// Buildings of the same size may come in another order: sort each run.
	for i := 0; i < len(lines); {
		j := i
		for j < len(lines) && strings.HasPrefix(lines[j], "BUILDING") {
			j++
		}
		sort.Strings(lines[i:j])
		i = max(j, i+1)
	}
	return strings.Join(lines, "\n")
}

// The anonymized city is the same city: same buildings, same floors, same
// counts, frame by frame.
func TestAnonymizedCityHasTheSameShape(t *testing.T) {
	h := secretRepo(t)
	if a, b := shape(plainOf(t, h)), shape(plainOf(t, Anonymize(h))); a != b {
		t.Errorf("the shape changed:\n--- original\n%s\n--- anonymized\n%s", a, b)
	}
}

func TestAnonymizedThisRepositoryHasTheSameShape(t *testing.T) {
	h, err := history.Load(context.Background(), "../..", history.Options{})
	if err != nil {
		t.Skipf("this is not a git checkout: %v", err)
	}
	if a, b := shape(plainOf(t, h)), shape(plainOf(t, Anonymize(h))); a != b {
		t.Errorf("the shape changed")
	}
}
