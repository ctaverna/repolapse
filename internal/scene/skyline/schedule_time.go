package skyline

import (
	"slices"

	"github.com/ctaverna/repolapse/internal/history"
)

const (
	// minStillDiv is the inverse of the smallest share one silence may take of
	// the replay, 1/50 (2%), as an integer so that every comparison is exact.
	minStillDiv = 50
	// stillMeanFactor sets the share of a small history: a silence may take
	// stillMeanFactor times the mean silence, that is stillMeanFactor/m of the
	// silences. The share is max(1/minStillDiv, stillMeanFactor/m): with fewer
	// than stillMeanFactor*minStillDiv silences the second is the larger, so a
	// small history is not held by one long silence, and with at most
	// stillMeanFactor silences there is no cap at all.
	stillMeanFactor = 4
)

// ScheduleTime returns what Schedule returns, but gives each commit a screen
// time that follows the committer times: a quiet period looks quiet and a
// busy one looks busy.
//
// The gap after a commit is the committer time of the next one minus its own,
// a negative gap counting as zero. With m silences (gaps above zero), none
// takes more than the share max(1/minStillDiv, stillMeanFactor/m) of the
// replay: the longer ones are cut to a common level that makes the longest
// silence take exactly that share, and the shorter ones keep their
// proportions. With stillMeanFactor silences or fewer there is no cap. The
// last commit gets the mean silence, so that it is not applied only on the
// last frame. With no silence at all the schedule is that of Schedule.
//
// The result is a pure function of the committer times and of the number of
// frames, and is valid for every int64 time. It returns nil when there are no
// commits.
func ScheduleTime(commits []history.Commit, frames int) []int {
	n := len(commits)
	if n == 0 {
		return nil
	}
	if frames < 1 {
		frames = 1
	}

	// The subtraction is done on floating point numbers so that it cannot
	// overflow. It is exact for times within ±2^53 seconds.
	gap := make([]float64, n-1)
	silences := 0
	for i := range gap {
		g := float64(commits[i+1].CTime) - float64(commits[i].CTime)
		if g > 0 {
			gap[i] = g
			silences++
		}
	}
	if silences == 0 {
		return Schedule(commits, frames)
	}

	cut := capSilences(gap, silences)
	sum := 0.0
	for _, c := range cut {
		sum += c
	}
	// The last commit takes the mean silence.
	tail := sum / float64(silences)

	// Scale so that the replay takes n units, as in Schedule, where the
	// epsilon of place is meaningful whatever the size of the times.
	scale := float64(n) / (sum + tail)
	starts := make([]float64, n)
	acc := 0.0
	for i := 0; i < n-1; i++ {
		starts[i] = acc * scale
		acc += cut[i]
	}
	starts[n-1] = acc * scale
	return place(starts, float64(n), frames)
}

// capSilences returns the screen time of each gap, in arbitrary units, after
// the cap. gap holds the gaps, zero or positive, and silences is the number
// of those above zero, which must be at least 1. A gap of zero stays zero.
//
// The share is q/p, as integers: stillMeanFactor/silences below
// stillMeanFactor*minStillDiv silences, 1/minStillDiv from there on (the two
// are equal at the border).
func capSilences(gap []float64, silences int) []float64 {
	cut := make([]float64, len(gap))
	copy(cut, gap)
	if silences <= stillMeanFactor {
		return cut
	}
	q, p := stillMeanFactor, silences
	if silences >= stillMeanFactor*minStillDiv {
		q, p = 1, minStillDiv
	}

	sorted := make([]float64, 0, silences)
	for _, g := range gap {
		if g > 0 {
			sorted = append(sorted, g)
		}
	}
	slices.Sort(sorted)
	// pre[k] is the sum of the k smallest silences, added from the smallest:
	// with a hostile time one silence can be 1.8e19 and the rest vanish next
	// to it in a sum that contains it, so the total minus the largest would
	// give a wrong level.
	pre := make([]float64, silences+1)
	for k, g := range sorted {
		pre[k+1] = pre[k] + g
	}

	// Cut the c largest silences to the level L, which makes L exactly q/p of
	// the total: pre[m-c] + c*L = T and L = q*T/p, so
	// L = q*pre[m-c] / (p - q*c). The right c is the first for which the next
	// largest silence is not above L. The divisor stays above zero until then,
	// and c stays below the number of silences (see design.md).
	for c := 0; p-q*c > 0 && c < silences; c++ {
		level := float64(q) * pre[silences-c] / float64(p-q*c)
		if sorted[silences-1-c] <= level {
			if c == 0 {
				return cut // no silence is above its share
			}
			for i, g := range gap {
				cut[i] = min(g, level)
			}
			return cut
		}
	}
	return cut
}
