package arcade

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

var autoLength = Length{Auto: true}

func TestGoldenDataOfAnInventedHistory(t *testing.T) {
	d, err := Build(invented(), "demo", autoLength)
	if err != nil {
		t.Fatal(err)
	}
	checkData(t, invented(), d)
	golden(t, "invented.golden", lines(t, d))
}

func TestTheSameHistoryGivesTheSameBytesTwice(t *testing.T) {
	for _, h := range []*history.History{invented(), randomHistory(rand.New(rand.NewSource(7))), randomHistory(rand.New(rand.NewSource(8)))} {
		var first []byte
		for run := 0; run < 3; run++ {
			d, err := Build(h, "same", autoLength)
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if run == 0 {
				first = b
			} else if !bytes.Equal(first, b) {
				t.Fatalf("run %d gives other bytes than the first", run)
			}
		}
	}
}

func TestBuildNeedsACommit(t *testing.T) {
	if _, err := Build(&history.History{}, "empty", autoLength); !errors.Is(err, ErrNoCommits) {
		t.Errorf("an empty history gave %v", err)
	}
}

func TestLengthOfTheDataIsTheSameForBothViews(t *testing.T) {
	d, _ := Build(invented(), "demo", Length{Seconds: 45})
	if d.Seconds != 45 {
		t.Errorf("length %v, want 45", d.Seconds)
	}
	d, _ = Build(invented(), "demo", autoLength)
	if want := autoLength.Resolve(len(d.Counts), len(invented().Commits)); d.Seconds != want {
		t.Errorf("length %v, want %v", d.Seconds, want)
	}
}

func TestCaptionIsTheLargestCommitThatIsNotAMerge(t *testing.T) {
	h := invented()
	d, _ := Build(h, "demo", autoLength)
	var caption Caption
	for b := len(d.Captions) - 1; b >= 0; b-- {
		if d.Captions[b].Subject == "core: first parser" {
			caption = d.Captions[b]
		}
	}
	if caption.Subject == "" || d.People[caption.Person] != "Ada Example" {
		t.Errorf("caption %+v", caption)
	}
	for _, c := range d.Captions {
		if strings.HasPrefix(c.Subject, "Merge") {
			t.Errorf("a merge is the caption: %+v", c)
		}
	}
	long := &history.History{Commits: []history.Commit{{Author: "A", CTime: 1, Subject: strings.Repeat("long ", 40), Changes: added("a")}}}
	d, _ = Build(long, "long", autoLength)
	if got := []rune(d.Captions[0].Subject); len(got) != captionRunes || got[len(got)-1] != '…' {
		t.Errorf("a long subject gave %q", string(got))
	}
}

// Names, paths and subjects that try to get out of their place are only text:
// the data holds them whole, with no control character or mark of direction.
func TestHostileNamesAreCleanedInTheData(t *testing.T) {
	h := &history.History{Repo: "hostile", Commits: []history.Commit{{
		Author:  "</script><img src=x onerror=alert(1)>\u202e",
		CTime:   100,
		Subject: "\x1b[2J\u202ereverse\nline </script>",
		Changes: added("a/\x00b\u202e.go", "</script>.js"),
	}}}
	d, err := Build(h, "<b>repo</b>\x07", autoLength)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(d)
	for _, bad := range []string{"\u202e", "\x1b", "\\u202e", "\\u001b", "\\u0000", "\\u0007"} {
		if bytes.Contains(raw, []byte(bad)) {
			t.Errorf("the data holds %q", bad)
		}
	}
	if d.Name != "<b>repo</b>" || d.People[0] != "</script><img src=x onerror=alert(1)>" {
		t.Errorf("name %q, person %q", d.Name, d.People[0])
	}
}

func TestExtremeTimesGiveUsableData(t *testing.T) {
	h := &history.History{Commits: []history.Commit{
		{Author: "A", CTime: math.MinInt64, Changes: added("a")},
		{Author: "B", CTime: 0, Changes: added("b")},
		{Author: "A", CTime: math.MaxInt64, Changes: modified("a")},
	}}
	d, err := Build(h, "extreme", autoLength)
	if err != nil {
		t.Fatal(err)
	}
	checkData(t, h, d)
	if _, err := json.Marshal(d); err != nil {
		t.Errorf("the data cannot be written: %v", err)
	}
}

func TestRandomHistoriesGiveConsistentData(t *testing.T) {
	for seed := int64(0); seed < 60; seed++ {
		h := randomHistory(rand.New(rand.NewSource(seed)))
		d, err := Build(h, "random", autoLength)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		checkData(t, h, d)
		if t.Failed() {
			t.Fatalf("seed %d", seed)
		}
	}
}

// FuzzBuild builds the data of random histories. The generator is the same as
// of the test above; the fuzzer chooses the seed.
func FuzzBuild(f *testing.F) {
	for _, seed := range []int64{0, 1, 2, 3, 42} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed int64) {
		h := randomHistory(rand.New(rand.NewSource(seed)))
		d, err := Build(h, "fuzz", autoLength)
		if err != nil {
			t.Fatal(err)
		}
		checkData(t, h, d)
		if _, err := json.Marshal(d); err != nil {
			t.Fatal(err)
		}
	})
}
