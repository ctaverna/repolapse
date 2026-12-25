package skyline

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

// gapsOf returns the gaps of the commits as ScheduleTime computes them.
func gapsOf(cs []history.Commit) ([]float64, int) {
	gap := make([]float64, len(cs)-1)
	m := 0
	for i := range gap {
		if g := float64(cs[i+1].CTime) - float64(cs[i].CTime); g > 0 {
			gap[i] = g
			m++
		}
	}
	return gap, m
}

// shareOf returns the share a silence may take, as the fraction q/p, for m
// silences: max(1/50, 4/m). It is written out here from the spec and does
// not use the constants of the code.
func shareOf(m int) (q, p int) {
	if m < 200 {
		return 4, m
	}
	return 1, 50
}

// levelByBisection finds the level L at which L is q/p of the sum of
// min(gap, L), by bisection. It is the slow reference for capSilences.
func levelByBisection(gap []float64, q, p int) float64 {
	total := func(l float64) float64 {
		s := 0.0
		for _, g := range gap {
			s += min(g, l)
		}
		return s
	}
	hi := 0.0
	for _, g := range gap {
		hi += g
	}
	lo := 0.0
	for range 400 {
		mid := (lo + hi) / 2
		if mid-total(mid)*float64(q)/float64(p) < 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

func sumOf(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s
}

// randomTimes builds n times, in order or not, with a mix of small and large
// steps.
func randomTimes(r *rand.Rand, n int) []history.Commit {
	cs := make([]history.Commit, n)
	var t int64 = 1_000_000_000
	for i := range cs {
		switch r.IntN(10) {
		case 0:
			t += r.Int64N(5 * 365 * day)
		case 1:
			t -= r.Int64N(30 * day)
		case 2:
			// same time
		default:
			t += r.Int64N(2 * day)
		}
		cs[i].CTime = t
	}
	return cs
}

func TestScheduleTimeEmpty(t *testing.T) {
	if got := ScheduleTime(nil, 10); got != nil {
		t.Errorf("ScheduleTime(nil) = %v, want nil", got)
	}
}

func TestScheduleTimeInvariantsRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 600; i++ {
		n := 1 + r.IntN(400)
		frames := r.IntN(300) // includes 0
		cs := randomTimes(r, n)
		want := max(1, frames)
		checkInvariants(t, ScheduleTime(cs, frames), n, want)
	}
}

func TestScheduleTimeIsPure(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	cs := randomTimes(r, 300)
	a := ScheduleTime(cs, 200)
	b := ScheduleTime(cs, 200)
	if !slices.Equal(a, b) {
		t.Error("two runs on the same input differ")
	}
}

func TestScheduleTimeCapRespected(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for i := 0; i < 600; i++ {
		// From 1 to 400 silences, so every share is met.
		cs := randomTimes(r, 2+r.IntN(400))
		gap, m := gapsOf(cs)
		if m == 0 {
			continue
		}
		cut := capSilences(gap, m)
		sum := sumOf(cut)
		q, p := shareOf(m)
		share := float64(q) / float64(p)
		if share >= 1 {
			if !slices.Equal(cut, gap) {
				t.Fatalf("case %d: %d silences are cut, want none", i, m)
			}
			continue
		}
		for j, c := range cut {
			if c > share*sum*(1+1e-9) {
				t.Fatalf("case %d: silence %d takes %.6f of the total, over %.6f", i, j, c/sum, share)
			}
		}
		// The longest silence takes exactly the share, or no silence is
		// above it and all are untouched.
		top := slices.Max(cut)
		if untouched := slices.Equal(cut, gap); !untouched && math.Abs(top-share*sum) > 1e-9*sum {
			t.Fatalf("case %d: longest cut silence %.6g, want %.6g", i, top, share*sum)
		}
	}
}

// checkLevel compares the largest screen time after the cap with the level
// found by bisection: they are equal when anything is cut, and the largest gap
// is below the level when nothing is.
func checkLevel(t *testing.T, name string, gap []float64, m int) {
	t.Helper()
	cut := capSilences(gap, m)
	q, p := shareOf(m)
	want := min(levelByBisection(gap, q, p), slices.Max(gap))
	if got := slices.Max(cut); math.Abs(got-want) > 1e-9*want {
		t.Fatalf("%s: largest screen time %g, bisection %g", name, got, want)
	}
}

func TestScheduleTimeCapMatchesBisection(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for i := 0; i < 600; i++ {
		cs := randomTimes(r, 2+r.IntN(450))
		gap, m := gapsOf(cs)
		if m == 0 {
			continue
		}
		checkLevel(t, "random", gap, m)
	}
	// The same with a hostile time among the others.
	for i := 0; i < 100; i++ {
		cs := randomTimes(r, 2+r.IntN(450))
		cs[r.IntN(len(cs))].CTime = []int64{math.MinInt64, math.MaxInt64, 1e16}[r.IntN(3)]
		gap, m := gapsOf(cs)
		if m == 0 {
			continue
		}
		checkLevel(t, "hostile", gap, m)
	}
}

// outlierHistory has m silences, all of an hour but one of huge seconds.
func outlierHistory(m int, huge int64) []history.Commit {
	cs := make([]history.Commit, m+1)
	for i := range cs {
		cs[i].CTime = int64(i) * 3600
	}
	for i := (m + 1) / 2; i < len(cs); i++ {
		cs[i].CTime += huge
	}
	return cs
}

func TestScheduleTimeCapAtTheBorders(t *testing.T) {
	// m silences need m+1 commits. With 4 or fewer there is no cap; from 5
	// the share is 4/m; at 200 and 201 it is 1/50.
	for _, m := range []int{1, 2, 3, 4, 5, 6, 198, 199, 200, 201, 202} {
		cs := outlierHistory(m, 1e9)
		gap, got := gapsOf(cs)
		if got != m {
			t.Fatalf("m = %d, built %d silences", m, got)
		}
		cut := capSilences(gap, m)
		checkLevel(t, "border", gap, m)
		q, p := shareOf(m)
		sum := sumOf(cut)
		if m <= 4 {
			if !slices.Equal(cut, gap) {
				t.Errorf("m = %d: silences are cut, want none", m)
			}
			continue
		}
		share := float64(q) / float64(p)
		top := slices.Max(cut)
		if top > share*sum*(1+1e-9) {
			t.Errorf("m = %d: longest silence takes %g of the total, over %g", m, top/sum, share)
		}
		// The huge silence is above its share, so it is cut to exactly it.
		if math.Abs(top-share*sum) > 1e-9*sum {
			t.Errorf("m = %d: longest silence takes %g of the total, want %g", m, top/sum, share)
		}
		checkInvariants(t, ScheduleTime(cs, 100), m+1, 100)
	}
}

func TestScheduleTimeShareHasNoJumpAt200(t *testing.T) {
	// The longest silence takes 1/50 of the total at 199 silences (4/199 is
	// a little above, so the cap is looser), exactly 1/50 at 200 and 201.
	for _, m := range []int{200, 201} {
		cut := capSilences(gapsOf(outlierHistory(m, 1e9)))
		if got := slices.Max(cut) / sumOf(cut); math.Abs(got-0.02) > 1e-12 {
			t.Errorf("m = %d: longest share %.15f, want 0.02", m, got)
		}
	}
	cut := capSilences(gapsOf(outlierHistory(199, 1e9)))
	if got := slices.Max(cut) / sumOf(cut); math.Abs(got-4.0/199) > 1e-12 {
		t.Errorf("m = 199: longest share %.15f, want %.15f", got, 4.0/199)
	}
}

func TestScheduleTimeNoCapWithFewSilences(t *testing.T) {
	// 1 to 4 silences: the dates as they are, however far apart.
	for m := 1; m <= 4; m++ {
		cs := make([]history.Commit, m+1)
		var tm int64
		for i := range cs {
			cs[i].CTime = tm
			tm += int64(1) << (10 * i)
		}
		gap, got := gapsOf(cs)
		if got != m {
			t.Fatalf("m = %d, built %d silences", m, got)
		}
		if cut := capSilences(gap, m); !slices.Equal(cut, gap) {
			t.Errorf("m = %d: cut = %v, want the gaps %v", m, cut, gap)
		}
	}
}

// The measured cases of design.md: the longest silence on screen, in seconds
// of a replay of the given length, with one long silence among the others.
func TestScheduleTimeSmallHistoryCases(t *testing.T) {
	for _, tc := range []struct {
		silences int
		seconds  float64
		longest  float64 // seconds on screen, within 0.05
	}{
		{22, 11, 1.9},
		{39, 10, 1.0},
		{79, 12, 0.6},
		{396, 27, 0.5},
	} {
		m := tc.silences
		cut := capSilences(gapsOf(outlierHistory(m, 1e9)))
		q, p := shareOf(m)
		// With the tail the total is the sum plus the mean silence.
		total := sumOf(cut) * (1 + 1/float64(m))
		got := slices.Max(cut) / total * tc.seconds
		if math.Abs(got-tc.longest) > 0.06 {
			t.Errorf("%d silences, %g s: longest %.2f s, want about %.1f (share %d/%d)", m, tc.seconds, got, tc.longest, q, p)
		}
	}
}

func TestScheduleTimeTwoCommitsSplitInHalves(t *testing.T) {
	// One silence: each commit takes half of the replay, as with Schedule when
	// there is no long gap.
	got := ScheduleTime(evenly(2), 10)
	want := Schedule(evenly(2), 10)
	if !slices.Equal(got, want) {
		t.Errorf("two commits: got %v, want %v", got, want)
	}
	// The same for a silence of years: the date does not matter with one.
	far := ScheduleTime(atTimes(0, 5*365*day), 10)
	if !slices.Equal(far, want) {
		t.Errorf("two commits years apart: got %v, want %v", far, want)
	}
	if far[3] != 1 || far[4] != 2 {
		t.Errorf("each commit should take half of the replay: %v", far)
	}
}

func TestScheduleTimeTailGivesLastCommitScreenTime(t *testing.T) {
	// 100 commits an hour apart, then a last one a day later. The last commit
	// takes the mean silence, so it is applied before the last frame; without
	// the tail it would start at the end of the replay.
	cs := evenly(100)
	cs = append(cs, history.Commit{CTime: cs[99].CTime + day})
	s := ScheduleTime(cs, 101)
	if s[len(s)-2] != 101 {
		t.Errorf("the frame before the last applies %d commits, want 101", s[len(s)-2])
	}
	if s[len(s)-3] != 100 {
		t.Errorf("two frames before the last apply %d commits, want 100", s[len(s)-3])
	}
}

func TestScheduleTimeFallsBackToCommits(t *testing.T) {
	cases := map[string][]history.Commit{
		"one commit":       evenly(1),
		"equal times":      commitsAt(5, 5, 5, 5),
		"time never ahead": commitsAt(50, 40, 30, 30, 10),
	}
	for name, cs := range cases {
		for _, frames := range []int{1, 7, 40} {
			got := ScheduleTime(cs, frames)
			want := Schedule(cs, frames)
			if !slices.Equal(got, want) {
				t.Errorf("%s, %d frames: got %v, want %v", name, frames, got, want)
			}
		}
	}
}

func TestScheduleTimeEqualTimesApplyTogether(t *testing.T) {
	// Commits at the same time are applied in the same frame.
	cs := atTimes(0, 10, 10, 10, 10, 20, 30, 40)
	s := ScheduleTime(cs, 8)
	if s[0] != 1 {
		t.Fatalf("first frame = %d, want 1", s[0])
	}
	for _, c := range s {
		if c == 2 || c == 3 || c == 4 {
			t.Errorf("commits at the same time were split: %v", s)
			break
		}
	}
}

func TestScheduleTimeZeroGapTakesNoTime(t *testing.T) {
	// Many silences of the same length and some zero gaps: the zero gaps add
	// nothing, so the schedule is that of the same history without the
	// repeated times, scaled to the number of commits.
	cs := make([]history.Commit, 0, 200)
	for i := 0; i < 100; i++ {
		cs = append(cs, history.Commit{CTime: int64(i) * day}, history.Commit{CTime: int64(i) * day})
	}
	s := ScheduleTime(cs, 100)
	checkInvariants(t, s, 200, 100)
	for f, c := range s {
		if c%2 != 0 {
			t.Fatalf("frame %d applies %d commits: a pair at one time was split: %v", f+1, c, s)
		}
	}
}

func TestScheduleTimeGoingBackCostsOneGap(t *testing.T) {
	// Times 100, 90, 120 give gaps 0 and 30.
	gap, m := gapsOf(atTimes(100, 90, 120))
	if m != 1 || gap[0] != 0 || gap[1] != 30 {
		t.Errorf("gaps = %v (m = %d), want [0 30] and 1", gap, m)
	}
	// A commit in the far future does not turn every later gap into zero.
	r := rand.New(rand.NewPCG(9, 10))
	cs := randomTimes(r, 300)
	cs[100].CTime += 50 * 365 * day
	_, m = gapsOf(cs)
	if m < 100 {
		t.Errorf("one wrong time removed silences: %d left", m)
	}
	checkInvariants(t, ScheduleTime(cs, 240), 300, 240)
}

func TestScheduleTimeOneOutlier(t *testing.T) {
	for _, pos := range []int{0, 1, 150, 298, 299} {
		cs := evenly(300)
		for i := pos; i < len(cs); i++ {
			cs[i].CTime += 1_000_000 * day
		}
		s := ScheduleTime(cs, 240)
		checkInvariants(t, s, 300, 240)
		// The outlier silence is cut to the share of one silence: the
		// replay does not stop for it.
		still := 0
		for f := 1; f < len(s); f++ {
			if s[f] == s[f-1] {
				still++
			}
		}
		if still > 240/5 {
			t.Errorf("outlier at %d: %d still frames of 240", pos, still)
		}
	}
	// An outlier at the start, going back to the normal times: one gap of
	// zero and the rest unchanged.
	cs := evenly(300)
	cs[0].CTime = math.MaxInt64
	checkInvariants(t, ScheduleTime(cs, 240), 300, 240)
	cs[299].CTime = math.MinInt64
	checkInvariants(t, ScheduleTime(cs, 240), 300, 240)
}

func hostileHistories() map[string][]history.Commit {
	many := func(f func(i int) int64, n int) []history.Commit {
		cs := make([]history.Commit, n)
		for i := range cs {
			cs[i].CTime = f(i)
		}
		return cs
	}
	return map[string][]history.Commit{
		"min beside max":      atTimes(math.MinInt64, math.MaxInt64),
		"max beside min":      atTimes(math.MaxInt64, math.MinInt64),
		"min max min max":     atTimes(math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64),
		"all min":             many(func(int) int64 { return math.MinInt64 }, 80),
		"all max":             many(func(int) int64 { return math.MaxInt64 }, 80),
		"all equal":           many(func(int) int64 { return 12345 }, 80),
		"all negative":        many(func(i int) int64 { return -1_000_000_000 + int64(i)*day }, 120),
		"all negative dense":  many(func(i int) int64 { return -int64(i) * 3600 }, 120),
		"descending":          many(func(i int) int64 { return int64(1000-i) * day }, 120),
		"huge and zero":       many(func(i int) int64 { return int64(i%2) * math.MaxInt64 }, 200),
		"min and zero":        many(func(i int) int64 { return int64(i%2) * math.MinInt64 }, 200),
		"min then zeros":      many(func(i int) int64 { return map[bool]int64{true: math.MinInt64, false: 0}[i == 0] }, 100),
		"zeros then max":      many(func(i int) int64 { return map[bool]int64{true: math.MaxInt64, false: 0}[i == 99] }, 100),
		"min to max in steps": many(func(i int) int64 { return math.MinInt64 + int64(i)*(math.MaxInt64/50) }, 101),
		"steady then max":     append(many(func(i int) int64 { return int64(i) * 60 }, 200), history.Commit{CTime: math.MaxInt64}),
		"min then steady":     append([]history.Commit{{CTime: math.MinInt64}}, many(func(i int) int64 { return int64(i) * 60 }, 200)...),
	}
}

func TestScheduleTimeHostileTimes(t *testing.T) {
	for name, cs := range hostileHistories() {
		for _, frames := range []int{1, 2, 24, 720} {
			s := ScheduleTime(cs, frames)
			checkInvariants(t, s, len(cs), frames)
		}
		if len(cs) > 1 {
			gap, m := gapsOf(cs)
			if m > 0 {
				cut := capSilences(gap, m)
				for i, c := range cut {
					if math.IsNaN(c) || math.IsInf(c, 0) || c < 0 {
						t.Errorf("%s: cut[%d] = %v", name, i, c)
					}
				}
			}
		}
	}
}

func TestScheduleTimeLevelWithHugeSilence(t *testing.T) {
	// One silence of 1.8e19 seconds beside 100 small ones: the level must
	// still be found, and match the bisection.
	cs := atTimes(math.MinInt64)
	var tm int64
	for i := 0; i < 100; i++ {
		tm += int64(1 + i%7)
		cs = append(cs, history.Commit{CTime: tm})
	}
	cs = append(cs, history.Commit{CTime: math.MaxInt64})
	gap, m := gapsOf(cs)
	checkLevel(t, "huge silence", gap, m)
	checkInvariants(t, ScheduleTime(cs, 240), len(cs), 240)
}

func FuzzScheduleTime(f *testing.F) {
	f.Add([]byte{}, uint16(10))
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}, uint16(1))
	seed := make([]byte, 0, 8*80)
	for i := 0; i < 80; i++ {
		seed = binary.BigEndian.AppendUint64(seed, uint64(i)*3600)
	}
	f.Add(seed, uint16(240))
	seed2 := slices.Clone(seed)
	binary.BigEndian.PutUint64(seed2[8*40:], math.MaxInt64)
	f.Add(seed2, uint16(720))
	f.Fuzz(func(t *testing.T, data []byte, frames uint16) {
		// Each time is 1 to 8 bytes, so that small times, in range of a real
		// date, and extreme ones both show up. The first byte of a group says
		// how many bytes follow and whether the time is negative.
		var cs []history.Commit
		for len(data) > 0 {
			k := int(data[0]&7) + 1
			neg := data[0]&8 != 0
			data = data[1:]
			if k > len(data) {
				k = len(data)
			}
			var v uint64
			for _, b := range data[:k] {
				v = v<<8 | uint64(b)
			}
			data = data[k:]
			ct := int64(v)
			if neg {
				ct = -ct - 1
			}
			cs = append(cs, history.Commit{CTime: ct})
		}
		fr := int(frames) % 2000
		s := ScheduleTime(cs, fr)
		if len(cs) == 0 {
			if s != nil {
				t.Fatalf("no commits, got %v", s)
			}
			return
		}
		checkInvariants(t, s, len(cs), max(1, fr))
	})
}
