package skyline

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

// frozenFile holds the output of Schedule for frozenCases, written once from
// the code as it was before the time schedule was added. The test never
// rewrites it: a change of the commits schedule must fail here.
const frozenFile = "testdata/schedule_frozen.json"

type frozenCase struct {
	name    string
	commits []history.Commit
	frames  int
}

// lcgTimes returns n committer times from a fixed linear congruential
// generator, so that the table does not depend on a library's sequence. Each
// step goes forward by up to spread seconds.
func lcgTimes(n int, seed uint64, spread uint64) []int64 {
	out := make([]int64, n)
	x := seed
	var t int64 = 1_500_000_000
	for i := range out {
		x = x*6364136223846793005 + 1442695040888963407
		t += int64((x >> 33) % spread)
		out[i] = t
	}
	return out
}

func atTimes(ts ...int64) []history.Commit {
	cs := make([]history.Commit, len(ts))
	for i, v := range ts {
		cs[i].CTime = v
	}
	return cs
}

func frozenCases() []frozenCase {
	long := atTimes(lcgTimes(400, 7, 30*86400)...)
	short := atTimes(lcgTimes(400, 11, 600)...)
	mixed := atTimes(lcgTimes(2000, 13, 3*86400)...)
	// A few silences of years among commits an hour apart: the bonus is
	// scaled down by its cap.
	bonusCapped := evenly(60)
	for i := 30; i < len(bonusCapped); i++ {
		bonusCapped[i].CTime += 20 * 365 * day
	}
	for i := 45; i < len(bonusCapped); i++ {
		bonusCapped[i].CTime += 9 * 365 * day
	}
	return []frozenCase{
		{"one commit one frame", evenly(1), 1},
		{"one commit many frames", evenly(1), 20},
		{"two commits", evenly(2), 10},
		{"even more commits than frames", evenly(1000), 50},
		{"even fewer commits than frames", evenly(5), 50},
		{"even equal", evenly(30), 30},
		{"frames below one", evenly(10), 0},
		{"frames negative", evenly(10), -5},
		{"one frame many commits", evenly(40), 1},
		{"short silences", short, 120},
		{"long silences", long, 120},
		{"mixed silences", mixed, 720},
		{"mixed silences many frames", mixed, 5000},
		{"short gaps with one long", commitsAt(0, 1, 2, 3, 100, 101, 102), 21},
		{"long gaps", commitsAt(0, 700, 2000, 14000, 14001, 14002), 24},
		{"just over seven days", commitsAt(0, 7, 8, 15, 16), 17},
		{"exactly seven days", atTimes(0, 7*day, 7*day+1, 14*day+1), 12},
		{"identical times", commitsAt(5, 5, 5, 5), 8},
		{"times going back", atTimes(1000*day, 10*day, 900*day, 2000*day, 100, 3000*day), 18},
		{"descending times", atTimes(100*day, 80*day, 60*day, 40*day, 20*day, 0), 12},
		{"negative times", atTimes(-5000*day, -4000*day, -4000*day+60, -1, 0, 20*day), 15},
		{"bonus capped", bonusCapped, 90},
		{"one outlier far in the future", atTimes(0, 60, 120, math.MaxInt64/2, 180, 240), 14},
		{"extreme min then max", atTimes(math.MinInt64, math.MaxInt64), 8},
		{"extreme max then min", atTimes(math.MaxInt64, math.MinInt64), 8},
		{"extreme alternating", atTimes(math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, 0, 60), 16},
		{"extreme all min", atTimes(math.MinInt64, math.MinInt64, math.MinInt64), 6},
		{"extreme all max", atTimes(math.MaxInt64, math.MaxInt64, math.MaxInt64, math.MaxInt64), 6},
		{"extreme huge then zero", atTimes(0, math.MaxInt64, 0, math.MaxInt64, 0), 10},
	}
}

func TestScheduleFrozen(t *testing.T) {
	data, err := os.ReadFile(frozenFile)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][]int
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	cases := frozenCases()
	if len(want) != len(cases) {
		t.Fatalf("%s has %d entries, the table has %d", frozenFile, len(want), len(cases))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			exp, ok := want[c.name]
			if !ok {
				t.Fatalf("no frozen output for %q", c.name)
			}
			got := Schedule(c.commits, c.frames)
			if !slices.Equal(got, exp) {
				t.Errorf("Schedule changed for %q:\n got  %v\n want %v", c.name, got, exp)
			}
		})
	}
}
