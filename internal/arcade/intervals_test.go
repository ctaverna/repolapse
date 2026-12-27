package arcade

import (
	"math"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

// spread makes n commits whose committer times go from first to first+span in equal steps.
func spread(n int, first, span int64) []history.Commit {
	commits := make([]history.Commit, n)
	for i := range commits {
		offset := int64(0)
		if n > 1 {
			offset = span * int64(i) / int64(n-1)
		}
		commits[i] = history.Commit{Author: "A", CTime: first + offset}
	}
	return commits
}

const year = 365 * 86400

// The table of the design: the intervals and the automatic length of a few histories.
func TestIntervalsAndAutoLength(t *testing.T) {
	for _, c := range []struct {
		name      string
		commits   int
		intervals int
		seconds   float64
	}{
		{"two commits", 2, 240, 10},
		{"a few commits", 20, 240, 10},
		{"a small project", 73, 283, 34},
		{"peps 2016-2020", 2592, 578, 70},
		{"bitcoin 2009-2012", 3468, 613, 74},
		{"redis 2009-2021", 10791, 660, 80},
		{"sqlite", 33535, 660, 80},
		{"more than the limit", 5_000_000, 660, 80},
	} {
		tl := Cut(spread(c.commits, 1_000_000_000, 12*year))
		if tl.Count != c.intervals {
			t.Errorf("%s: %d intervals, want %d", c.name, tl.Count, c.intervals)
		}
		if got := (Length{Auto: true}).Resolve(tl.Count, c.commits); got != c.seconds {
			t.Errorf("%s: auto length %v s, want %v s", c.name, got, c.seconds)
		}
	}
}

func TestAutoLengthIsHalfASecondForEachCommitAtMost(t *testing.T) {
	// 30 commits in 240 intervals would give 29 s, but half a second each is 15.
	if got := (Length{Auto: true}).Resolve(240, 30); got != 15 {
		t.Errorf("30 commits: %v s, want 15", got)
	}
	// A fixed length is kept as it is.
	if got := (Length{Seconds: 42.5}).Resolve(240, 3); got != 42.5 {
		t.Errorf("fixed length: %v s, want 42.5", got)
	}
}

func TestCutPlacesCommitsInOrder(t *testing.T) {
	tl := Cut(spread(500, 1_500_000_000, 3*year))
	if tl.Of[0] != 0 || tl.Of[len(tl.Of)-1] != tl.Count-1 {
		t.Errorf("first and last commit in intervals %d and %d of %d", tl.Of[0], tl.Of[len(tl.Of)-1], tl.Count)
	}
	for i := 1; i < len(tl.Of); i++ {
		if tl.Of[i] < tl.Of[i-1] {
			t.Fatalf("commit %d is in interval %d, before the %d of the commit before", i, tl.Of[i], tl.Of[i-1])
		}
	}
	// Equal slices of calendar time: 3 years in 415 intervals is about 2.6 days each.
	if days := float64(tl.Size) / 86400; days < 2.5 || days > 2.8 {
		t.Errorf("an interval lasts %.1f days", days)
	}
}

func TestCutPutsACommitThatGoesBackInTheIntervalOfTheOneBefore(t *testing.T) {
	commits := spread(300, 1_600_000_000, year)
	commits[100].CTime = commits[0].CTime - 5*year // before the first
	commits[200].CTime = commits[150].CTime - year // a year back, in the middle
	tl := Cut(commits)
	if tl.Of[100] != tl.Of[99] {
		t.Errorf("a commit before the first is in interval %d, the one before is in %d", tl.Of[100], tl.Of[99])
	}
	if tl.Of[200] != tl.Of[199] {
		t.Errorf("a commit that goes back is in interval %d, the one before is in %d", tl.Of[200], tl.Of[199])
	}
}

func TestCutHoldsAtTheExtremesOfInt64(t *testing.T) {
	for name, times := range map[string][]int64{
		"the whole range":    {math.MinInt64, 0, math.MaxInt64},
		"the end first":      {math.MaxInt64, math.MinInt64, math.MaxInt64},
		"the start twice":    {math.MinInt64, math.MinInt64},
		"the end only":       {math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64},
		"around the zero":    {-1, 0, 1},
		"one near the limit": {math.MaxInt64 - 100, math.MaxInt64 - 10},
	} {
		commits := make([]history.Commit, len(times))
		for i, ct := range times {
			commits[i].CTime = ct
		}
		tl := Cut(commits)
		if tl.Count < 1 || tl.Count > maxIntervals {
			t.Errorf("%s: %d intervals", name, tl.Count)
		}
		for i, interval := range tl.Of {
			if interval < 0 || interval >= tl.Count {
				t.Errorf("%s: commit %d is in interval %d of %d", name, i, interval, tl.Count)
			}
		}
	}
	// The whole range of times fills all the intervals the history may have.
	commits := []history.Commit{{CTime: math.MinInt64}, {CTime: 0}, {CTime: math.MaxInt64}}
	tl := Cut(commits)
	if tl.Of[0] != 0 || tl.Of[2] != tl.Count-1 || tl.Count != minIntervals {
		t.Errorf("the whole range: intervals %v of %d", tl.Of, tl.Count)
	}
}

func TestCutOfOneCommitAndOfMinutes(t *testing.T) {
	one := Cut([]history.Commit{{CTime: 1_700_000_000}})
	if one.Count != 1 || one.Of[0] != 0 || one.Size != 60 {
		t.Errorf("one commit: %+v", one)
	}
	// Ten minutes: no interval is shorter than 60 seconds, so there are 11, not 240.
	minutes := Cut(spread(50, 1_700_000_000, 600))
	if minutes.Size != 60 || minutes.Count != 11 {
		t.Errorf("ten minutes: %d intervals of %d s, want 11 of 60", minutes.Count, minutes.Size)
	}
	// The length of such a history is not shorter than 10 seconds.
	if got := (Length{Auto: true}).Resolve(minutes.Count, 50); got != 10 {
		t.Errorf("auto length of ten minutes: %v s, want 10", got)
	}
}

func TestParseLength(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Length
		ok   bool
	}{
		{"auto", Length{Auto: true}, true},
		{" AUTO ", Length{Auto: true}, true},
		{"10", Length{Seconds: 10}, true},
		{"600", Length{Seconds: 600}, true},
		{"42.5", Length{Seconds: 42.5}, true},
		{"9.99", Length{}, false},
		{"601", Length{}, false},
		{"0", Length{}, false},
		{"-30", Length{}, false},
		{"", Length{}, false},
		{"NaN", Length{}, false},
		{"Inf", Length{}, false},
		{"1e400", Length{}, false},
		{"soon", Length{}, false},
	} {
		got, err := ParseLength(c.in)
		if (err == nil) != c.ok || err == nil && got != c.want {
			t.Errorf("ParseLength(%q) = %+v, %v", c.in, got, err)
		}
	}
}
