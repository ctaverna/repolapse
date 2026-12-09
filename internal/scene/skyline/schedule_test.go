package skyline

import (
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

const day = 86400

// commitsAt builds commits whose committer times are the given days.
func commitsAt(days ...int64) []history.Commit {
	cs := make([]history.Commit, len(days))
	for i, d := range days {
		cs[i].CTime = d * day
	}
	return cs
}

// evenly returns n commits one hour apart: no long gaps.
func evenly(n int) []history.Commit {
	cs := make([]history.Commit, n)
	for i := range cs {
		cs[i].CTime = int64(i) * 3600
	}
	return cs
}

func checkInvariants(t *testing.T, s []int, n, frames int) {
	t.Helper()
	if len(s) != frames {
		t.Fatalf("len = %d, want %d", len(s), frames)
	}
	if s[0] < 1 {
		t.Errorf("first frame applies %d commits, want at least 1", s[0])
	}
	if s[len(s)-1] != n {
		t.Errorf("last frame applies %d commits, want %d", s[len(s)-1], n)
	}
	for i := 1; i < len(s); i++ {
		if s[i] < s[i-1] {
			t.Fatalf("schedule decreases at frame %d: %d after %d", i+1, s[i], s[i-1])
		}
		if s[i] > n {
			t.Fatalf("frame %d applies %d commits, more than %d", i+1, s[i], n)
		}
	}
}

func TestScheduleEmpty(t *testing.T) {
	if got := Schedule(nil, 10); got != nil {
		t.Errorf("Schedule(nil) = %v, want nil", got)
	}
}

func TestScheduleInvariants(t *testing.T) {
	cases := []struct {
		name           string
		commits        []history.Commit
		frames         int
		wantFrames     int
		wantLastCommit int
	}{
		{"one commit one frame", evenly(1), 1, 1, 1},
		{"one commit many frames", evenly(1), 20, 20, 1},
		{"more commits than frames", evenly(1000), 50, 50, 1000},
		{"fewer commits than frames", evenly(5), 50, 50, 5},
		{"equal", evenly(30), 30, 30, 30},
		{"frames below one", evenly(10), 0, 1, 10},
		{"long gaps", commitsAt(0, 700, 2000, 14000, 14001, 14002), 24, 24, 6},
		{"identical times", commitsAt(5, 5, 5, 5), 8, 8, 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Schedule(c.commits, c.frames)
			checkInvariants(t, s, c.wantLastCommit, c.wantFrames)
		})
	}
}

func TestScheduleEvenWithoutGaps(t *testing.T) {
	// 100 commits an hour apart over 10 frames: ten commits per frame. A
	// commit counts as applied as soon as its start time is reached, as in
	// the reference program, so each frame is one commit ahead of the exact
	// multiple, except the last, which is always the total.
	s := Schedule(evenly(100), 10)
	for i, got := range s {
		want := (i+1)*10 + 1
		if i == len(s)-1 {
			want = 100
		}
		if got != want {
			t.Errorf("frame %d applies %d commits, want %d", i+1, got, want)
		}
	}
}

func TestScheduleShortGapsGetNoBonus(t *testing.T) {
	// Seven days exactly is not above the threshold.
	withGap := commitsAt(0, 7, 14, 21, 28, 35, 42, 49, 56, 63)
	got := Schedule(withGap, 10)
	want := Schedule(evenly(10), 10)
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("frame %d: got %d, want %d", i+1, got[i], want[i])
		}
	}
}

func TestScheduleLongGapLingers(t *testing.T) {
	// Four early commits, a gap of about 33 years, then 96 close together.
	cs := make([]history.Commit, 0, 100)
	for _, d := range []int64{0, 1, 2, 3} {
		cs = append(cs, history.Commit{CTime: d * day})
	}
	for i := 0; i < 96; i++ {
		cs = append(cs, history.Commit{CTime: 12000*day + int64(i)*3600})
	}
	frames := 100

	flat := Schedule(evenly(100), frames)
	bonus := Schedule(cs, frames)
	checkInvariants(t, bonus, 100, frames)

	// With the bonus, the frames spent before the 5th commit appears grow.
	framesBefore := func(s []int, k int) int {
		c := 0
		for _, v := range s {
			if v < k {
				c++
			}
		}
		return c
	}
	if a, b := framesBefore(bonus, 5), framesBefore(flat, 5); a <= b {
		t.Errorf("frames before the gap ends: %d with bonus, %d without; want more with the bonus", a, b)
	}
}

func TestScheduleBonusIsCapped(t *testing.T) {
	// Every gap is huge. Without the cap the bonus would dwarf the commits;
	// with it, the share of time spent before the last commit stays near the
	// cap, so the last commits still get frames of their own.
	n := 100
	cs := make([]history.Commit, n)
	for i := range cs {
		cs[i].CTime = int64(i) * 5000 * day
	}
	s := Schedule(cs, 125)
	checkInvariants(t, s, n, 125)

	// Total weight is n + 0.25n = 1.25n, so 125 frames give one frame per
	// weight unit: no frame may add more than one commit once the bonus is
	// spread over the gaps.
	for i := 1; i < len(s); i++ {
		if s[i]-s[i-1] > 1 {
			t.Fatalf("frame %d adds %d commits; the cap should keep the pace at one at most", i+1, s[i]-s[i-1])
		}
	}
}
