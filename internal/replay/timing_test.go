package replay

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

const (
	day  = 86400
	week = 604800
)

// inWeeks builds n commits in exactly w distinct weeks (n >= w), commit i in
// week i mod w, with a time inside the week that is different for each.
func inWeeks(n, w int) []history.Commit {
	cs := make([]history.Commit, n)
	for i := range cs {
		cs[i].CTime = 1_000_000_000/week*week + int64(i%w)*week + int64(i/w)*60
	}
	slices.SortStableFunc(cs, func(a, b history.Commit) int {
		switch {
		case a.CTime < b.CTime:
			return -1
		case a.CTime > b.CTime:
			return 1
		}
		return 0
	})
	return cs
}

func atTimes(ts ...int64) []history.Commit {
	cs := make([]history.Commit, len(ts))
	for i, v := range ts {
		cs[i].CTime = v
	}
	return cs
}

func TestAutoSecondsTable(t *testing.T) {
	// Commits and active weeks of real histories, and the length each gets.
	for _, c := range []struct {
		name string
		n, w int
		want float64
	}{
		{"bitcoin 2009-2012", 3468, 156, 49},
		{"cpython 1990-2000", 15681, 493, 78},
		{"free-programming-books 2013-2014", 2800, 64, 38},
		{"freecodecamp 2018-2019", 9850, 79, 47},
		{"git 2005-2006", 7631, 91, 47},
		{"kubernetes 2014-2015", 22669, 83, 52},
		{"node 2015-2018", 14669, 209, 63},
		{"postgres 1996-2005", 21738, 495, 81},
		{"progit2", 2912, 405, 61},
		{"rfcs 2014-2016", 2508, 146, 46},
		{"sqlite", 33535, 1343, 110},
		{"terraform 2016-2017", 8865, 55, 42},
		{"postgres whole, first parent", 66356, 1589, 120},
		{"peps whole, first parent", 11024, 1246, 94},
		{"23 commits in 18 days", 23, 4, 11},
	} {
		got := AutoSeconds(inWeeks(c.n, c.w))
		if got != c.want {
			t.Errorf("%s: AutoSeconds = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAutoSecondsRanges(t *testing.T) {
	// A few months: about 15 to 30 seconds. Decades: one to two minutes.
	for _, c := range []struct {
		n, w   int
		lo, hi float64
	}{
		{300, 13, 15, 30},
		{6000, 13, 15, 30},
		{60, 9, 10, 20},
		{200, 1040, 30, 40},
		{30000, 1300, 60, 120},
	} {
		if got := AutoSeconds(inWeeks(c.n, min(c.w, c.n))); got < c.lo || got > c.hi {
			t.Errorf("%d commits in %d weeks: %v, want %v to %v", c.n, c.w, got, c.lo, c.hi)
		}
	}
}

func TestAutoSecondsClamps(t *testing.T) {
	if got := AutoSeconds(inWeeks(1, 1)); got != autoMin {
		t.Errorf("one commit: %v, want %d", got, autoMin)
	}
	for _, n := range []int{2, 10, 20} {
		if got := AutoSeconds(inWeeks(n, n)); got != autoMin {
			t.Errorf("%d commits: %v, want the minimum %d", n, got, autoMin)
		}
	}
	// The largest: a history of a million commits in 100,000 weeks.
	if got := AutoSeconds(inWeeks(1_000_000, 100_000)); got != autoMax {
		t.Errorf("huge history: %v, want the maximum %d", got, autoMax)
	}
}

func TestAutoSecondsCapPerCommit(t *testing.T) {
	// 30 commits in 30 weeks: 18 s by the formula, 15 s by the cap.
	if got := AutoSeconds(inWeeks(30, 30)); got != 15 {
		t.Errorf("30 commits in 30 weeks: %v, want 15", got)
	}
	// 25 commits in 25 weeks: 17 s by the formula, 12.5 by the cap, rounded
	// up after the clamps.
	if got := AutoSeconds(inWeeks(25, 25)); got != 13 {
		t.Errorf("25 commits in 25 weeks: %v, want 13", got)
	}
	// 100 commits in 100 weeks: the cap (50) is far above the formula.
	f := autoCoef * math.Pow(100, autoWeeksExp+autoCommitsExp)
	if got := AutoSeconds(inWeeks(100, 100)); got != math.Round(f) {
		t.Errorf("100 commits in 100 weeks: %v, want %v", got, math.Round(f))
	}
}

func TestActiveWeeksAcrossTheEpoch(t *testing.T) {
	for _, c := range []struct {
		name  string
		times []int64
		want  int
	}{
		{"one", []int64{0}, 1},
		{"same week at the start", []int64{0, 1, week - 1}, 1},
		{"next week", []int64{0, week}, 2},
		{"across zero", []int64{-1, 0}, 2},
		{"negative week", []int64{-week, -1}, 1},
		{"negative weeks apart", []int64{-week, -week - 1}, 2},
		{"week of zero has no double", []int64{-week + 1, -1, 0, week - 1}, 2},
		{"unsorted", []int64{3 * week, 0, 3*week + 5, 5}, 2},
		{"extremes", []int64{math.MinInt64, math.MaxInt64, math.MinInt64 + 1}, 2},
	} {
		if got := activeWeeks(atTimes(c.times...)); got != c.want {
			t.Errorf("%s: %d weeks, want %d", c.name, got, c.want)
		}
	}
}

func TestFloorDiv(t *testing.T) {
	for _, c := range []struct{ a, b, want int64 }{
		{0, 7, 0}, {6, 7, 0}, {7, 7, 1}, {-1, 7, -1}, {-7, 7, -1}, {-8, 7, -2},
		{math.MinInt64, 7, math.MinInt64/7 - 1}, {math.MaxInt64, 7, math.MaxInt64 / 7},
	} {
		if got := floorDiv(c.a, c.b); got != c.want {
			t.Errorf("floorDiv(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestAutoSecondsHostileTimes(t *testing.T) {
	for _, cs := range [][]history.Commit{
		atTimes(math.MinInt64),
		atTimes(math.MaxInt64, math.MinInt64),
		atTimes(5, 5, 5),
	} {
		if got := AutoSeconds(cs); got < autoMin || got > autoMax || got != math.Trunc(got) {
			t.Errorf("AutoSeconds = %v", got)
		}
	}
}

func TestPickPaceThresholds(t *testing.T) {
	for _, c := range []struct {
		still, burst float64
		want         Pace
	}{
		{0, 0, PaceTime},
		{autoStillMax, autoBurstMax, PaceTime},
		{math.Nextafter(autoStillMax, 1), autoBurstMax, PaceCommits},
		{autoStillMax, math.Nextafter(autoBurstMax, 1), PaceCommits},
		{math.Nextafter(autoStillMax, 0), math.Nextafter(autoBurstMax, 0), PaceTime},
		{1, 1, PaceCommits},
		{0.97, 0.087, PaceCommits},
		{0.37, 0.03, PaceTime},
	} {
		if got := pickPace(c.still, c.burst); got != c.want {
			t.Errorf("pickPace(%v, %v) = %s, want %s", c.still, c.burst, got, c.want)
		}
	}
	if autoStillMax != 0.50 || autoBurstMax != 0.05 || autoPaceFPS != 12 {
		t.Error("the rule changed: update the table of design.md")
	}
}

// steady is n commits spread evenly in time over the given days.
func steady(n, days int) []history.Commit {
	cs := make([]history.Commit, n)
	for i := range cs {
		cs[i].CTime = 1_500_000_000 + int64(i)*int64(days)*day/int64(n)
	}
	return cs
}

func TestAutoPaceSyntheticHistories(t *testing.T) {
	// 5,000 commits in a day, then 100 over three years.
	imported := steady(5000, 1)
	for i := 0; i < 100; i++ {
		imported = append(imported, history.Commit{CTime: 1_500_000_000 + 2*day + int64(i)*3*365*day/100})
	}
	// 30 bursts of 100 commits in a day, over two years: only to check that
	// it gives a pace, the design puts it on the limit.
	var bursts []history.Commit
	for b := 0; b < 30; b++ {
		for i := 0; i < 100; i++ {
			bursts = append(bursts, history.Commit{CTime: 1_500_000_000 + int64(b)*24*day + int64(i)*day/100})
		}
	}
	for _, c := range []struct {
		name string
		cs   []history.Commit
		want Pace
	}{
		{"burst of thousands in a day", imported, PaceCommits},
		{"steady, 2,000 commits over five years", steady(2000, 5*365), PaceTime},
		{"23 commits in 18 days", steady(23, 18), PaceCommits},
		{"one commit", steady(1, 1), PaceCommits},
		{"two commits", steady(2, 400), PaceCommits},
		{"same time", atTimes(7, 7, 7, 7, 7, 7), PaceCommits},
	} {
		secs := AutoSeconds(c.cs)
		if got := AutoPace(c.cs, secs); got != c.want {
			t.Errorf("%s (%v s): %s, want %s", c.name, secs, got, c.want)
		}
	}
	if got := AutoPace(bursts, AutoSeconds(bursts)); got != PaceTime && got != PaceCommits {
		t.Errorf("bursts: %q", got)
	}
}

func TestAutoPaceRandomOverTwentyYears(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	cs := make([]history.Commit, 200)
	for i := range cs {
		cs[i].CTime = 1_000_000_000 + r.Int64N(20*365*day)
	}
	slices.SortFunc(cs, func(a, b history.Commit) int { return int(a.CTime - b.CTime) })
	// Most weeks have no commit: the dates leave the picture still.
	if got := AutoPace(cs, AutoSeconds(cs)); got != PaceCommits {
		t.Errorf("200 commits over 20 years: %s, want commits", got)
	}
}

func TestAutoPaceDoesNotDependOnFPS(t *testing.T) {
	h := &history.History{Commits: steady(2000, 5*365)}
	a := Pacing{Pace: PaceAuto, AutoDuration: true}.Resolve(h, 6)
	b := Pacing{Pace: PaceAuto, AutoDuration: true}.Resolve(h, 60)
	if a.Pace != b.Pace || a.Seconds != b.Seconds {
		t.Errorf("fps changed the choice: %+v, %+v", a, b)
	}
	if a.Frames != FrameCount(a.Seconds, 6) || b.Frames != FrameCount(b.Seconds, 60) {
		t.Errorf("frames %d and %d do not follow the length", a.Frames, b.Frames)
	}
}

func TestResolve(t *testing.T) {
	h := &history.History{Commits: steady(2000, 5*365)}
	auto := AutoSeconds(h.Commits)
	for _, c := range []struct {
		name string
		p    Pacing
		want Resolved
	}{
		{"zero is the default, auto and auto", Pacing{}, Resolved{Timing: Timing{Frames: int(auto) * 12, Pace: PaceTime}, Seconds: auto, AutoDuration: true, AutoPace: true}},
		{"commits, number", Pacing{Pace: PaceCommits, Duration: 30}, Resolved{Timing: Timing{Frames: 360, Pace: PaceCommits}, Seconds: 30}},
		{"time, number", Pacing{Pace: PaceTime, Duration: 30}, Resolved{Timing: Timing{Frames: 360, Pace: PaceTime}, Seconds: 30}},
		{"auto pace, number", Pacing{Pace: PaceAuto, Duration: 30}, Resolved{Timing: Timing{Frames: 360, Pace: PaceTime}, Seconds: 30, AutoPace: true}},
		{"commits, auto length", Pacing{Pace: PaceCommits, AutoDuration: true}, Resolved{Timing: Timing{Frames: int(auto) * 12, Pace: PaceCommits}, Seconds: auto, AutoDuration: true}},
		{"time, auto length", Pacing{Pace: PaceTime, AutoDuration: true}, Resolved{Timing: Timing{Frames: int(auto) * 12, Pace: PaceTime}, Seconds: auto, AutoDuration: true}},
		{"both auto", Pacing{Pace: PaceAuto, AutoDuration: true}, Resolved{Timing: Timing{Frames: int(auto) * 12, Pace: PaceTime}, Seconds: auto, AutoDuration: true, AutoPace: true}},
		{"only a pace, the default length is auto", Pacing{Pace: PaceTime}, Resolved{Timing: Timing{Frames: int(auto) * 12, Pace: PaceTime}, Seconds: auto, AutoDuration: true}},
		{"only a pace and 60 seconds", Pacing{Pace: PaceCommits, Duration: 60}, Resolved{Timing: Timing{Frames: 720, Pace: PaceCommits}, Seconds: 60}},
		{"only a length, the default pace is auto", Pacing{Duration: 5}, Resolved{Timing: Timing{Frames: 60, Pace: PaceTime}, Seconds: 5, AutoPace: true}},
	} {
		if got := c.p.Resolve(h, 12); got != c.want {
			t.Errorf("%s:\n got  %+v\n want %+v", c.name, got, c.want)
		}
	}
}

func TestResolveNeverGivesAutoPace(t *testing.T) {
	for _, cs := range [][]history.Commit{steady(1, 1), steady(30, 3), atTimes(3, 3), steady(5000, 2)} {
		r := Pacing{Pace: PaceAuto, AutoDuration: true}.Resolve(&history.History{Commits: cs}, 24)
		if r.Pace != PaceCommits && r.Pace != PaceTime {
			t.Errorf("pace %q", r.Pace)
		}
		if r.Frames < 1 {
			t.Errorf("frames %d", r.Frames)
		}
	}
}

func TestTimingSchedule(t *testing.T) {
	// A burst, then a slow stretch: the two paces differ.
	cs := append(steady(300, 2), steady(300, 2000)[1:]...)
	for i := 300; i < len(cs); i++ {
		cs[i].CTime += 3 * day
	}
	if got, want := (Timing{Frames: 90}).Schedule(cs), (Timing{Frames: 90, Pace: PaceCommits}).Schedule(cs); !slices.Equal(got, want) {
		t.Error("the zero pace is not commits")
	}
	if slices.Equal((Timing{Frames: 90, Pace: PaceTime}).Schedule(cs), (Timing{Frames: 90}).Schedule(cs)) {
		t.Error("time and commits gave the same schedule on a history that differs")
	}
}

func TestParsePace(t *testing.T) {
	for in, want := range map[string]Pace{"": "", "commits": PaceCommits, " Time ": PaceTime, "AUTO": PaceAuto, "\tCommits\n": PaceCommits} {
		if got, err := ParsePace(in); err != nil || got != want {
			t.Errorf("ParsePace(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"day", "tim e", "commit", "0", "auto,time"} {
		_, err := ParsePace(in)
		if err == nil || !strings.Contains(err.Error(), "unknown pace") || !strings.Contains(err.Error(), "commits, time or auto") {
			t.Errorf("ParsePace(%q) error = %v", in, err)
		}
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]Duration{
		"60": {Seconds: 60}, " 2.5 ": {Seconds: 2.5}, "auto": {Auto: true}, " AUTO ": {Auto: true}, "Auto": {Auto: true}, "1e1": {Seconds: 10},
		"0": {Seconds: 0}, "-3": {Seconds: -3},
	} {
		if got, err := ParseDuration(in); err != nil || got != want {
			t.Errorf("ParseDuration(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "10s", "au to", "1,5"} {
		if _, err := ParseDuration(in); err == nil {
			t.Errorf("ParseDuration(%q) should fail", in)
		}
	}
}

func TestSetTiming(t *testing.T) {
	h := cityRepo(t)
	r := New(h, "demo", Timing{Frames: 60}, 12)
	r.Grid(30)
	steps := r.Steps()
	r.SetTiming(Timing{Frames: 90, Pace: PaceTime})
	if r.Frames() != 90 || r.Steps() != steps+30 {
		t.Errorf("frames %d, steps %d after SetTiming", r.Frames(), r.Steps())
	}
	if r.Timing() != (Timing{Frames: 90, Pace: PaceTime}) {
		t.Errorf("timing = %+v", r.Timing())
	}
	fresh := New(h, "demo", Timing{Frames: 90, Pace: PaceTime}, 12)
	for _, step := range []int{1, 45, 90, r.Steps()} {
		if got, want := r.Grid(step).Hash(), fresh.Grid(step).Hash(); got != want {
			t.Errorf("step %d differs from a fresh replay", step)
		}
	}
	r.SetTiming(Timing{Frames: 0})
	if r.Frames() != 1 {
		t.Errorf("frames = %d, want at least 1", r.Frames())
	}
}

func TestAutoPaceSmallHistoryStillShare(t *testing.T) {
	// 23 commits in 18 days: 22 silences, capped at 4/22 of the replay. At
	// its resolved length (11 s, 132 frames at 12 fps) 83% of the frames are
	// still, over the limit, so the pace is commits.
	// 23 commits spread over 18 days, which touch four calendar weeks.
	cs := make([]history.Commit, 23)
	for i := range cs {
		cs[i].CTime = 1_500_000_000 + int64(i)*18*day/22 - 3*day
	}
	secs := AutoSeconds(cs)
	if secs != 11 {
		t.Fatalf("length = %v s, want 11", secs)
	}
	sched := skyline.ScheduleTime(cs, FrameCount(secs, autoPaceFPS))
	still, prev := 0, 0
	for f, applied := range sched {
		if f > 0 && applied == prev {
			still++
		}
		prev = applied
	}
	if got := float64(still) / float64(len(sched)); got < 0.82 || got > 0.84 {
		t.Errorf("still share = %.3f, want about 0.83", got)
	}
	if got := AutoPace(cs, secs); got != PaceCommits {
		t.Errorf("pace = %s, want commits", got)
	}
}
