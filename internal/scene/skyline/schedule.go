// Package skyline is the city skyline scene: the logic that turns a history
// into buildings, a camera and a pace, with no drawing.
package skyline

import (
	"math"

	"github.com/ctaverna/repolapse/internal/history"
)

const (
	// longGapDays is the silence, in days, above which a gap between two
	// commits earns extra screen time.
	longGapDays = 7.0
	// maxBonusShare caps the total extra time as a share of the commit count.
	maxBonusShare = 0.25
)

// Schedule returns, for every frame, how many commits have been applied by
// the end of that frame. The result has exactly max(1, frames) entries, never
// decreases, applies at least one commit at the first frame and ends at
// len(commits).
//
// Time is shared equally between commits. A silence of more than seven days
// between two commits adds a bonus that grows with the logarithm of the gap,
// so that long pauses (for example 1972, 1974 and 1988 in the history of Go)
// stay on screen a little. The bonus is scaled down if it would exceed a
// quarter of the number of commits.
//
// It returns nil when there are no commits.
func Schedule(commits []history.Commit, frames int) []int {
	n := len(commits)
	if n == 0 {
		return nil
	}
	if frames < 1 {
		frames = 1
	}

	bonus := make([]float64, n)
	perGap := math.Max(1, float64(n)/250)
	sum := 0.0
	for i := 0; i < n-1; i++ {
		days := float64(commits[i+1].CTime-commits[i].CTime) / 86400
		if days > longGapDays {
			bonus[i] = math.Log10(days) * perGap
			sum += bonus[i]
		}
	}
	if limit := maxBonusShare * float64(n); sum > limit {
		k := limit / sum
		for i := range bonus {
			bonus[i] *= k
		}
	}

	// starts[i] is the moment, in weight units, at which commit i begins.
	starts := make([]float64, n)
	acc := 0.0
	for i := 0; i < n; i++ {
		starts[i] = acc
		acc += 1 + bonus[i]
	}

	return place(starts, acc, frames)
}

// place turns the start of each commit, in weight units, into a count of
// applied commits for each of max(1, frames) frames. total is the length of
// the replay in the same units. The count never decreases, is at least 1 at
// the first frame and is len(starts) at the last.
func place(starts []float64, total float64, frames int) []int {
	n := len(starts)
	if frames < 1 {
		frames = 1
	}
	out := make([]int, frames)
	j := 0
	for f := 1; f <= frames; f++ {
		t := total * float64(f) / float64(frames)
		for j < n && starts[j] <= t+1e-9 {
			j++
		}
		out[f-1] = max(1, j)
	}
	out[frames-1] = n
	return out
}
