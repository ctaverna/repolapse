// Package arcade turns a history into the data of the arcade page: a pixel-art
// mine in which time goes down, seen in two ways, by authors and by sediments.
//
// Everything here is a pure function of the history. The page draws and
// simulates; this package decides what needs the whole history: the intervals
// time is cut into, who has a shaft and when, which files are blocks, the
// keywords and the length. The same history and options give the same bytes.
package arcade

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

// The shape of the intervals and of the length (requirements R3).
const (
	// minIntervals and maxIntervals bound the number of intervals.
	minIntervals = 240
	maxIntervals = 660
	// intervalCoef and intervalExp give the number of intervals from the commits:
	// round(intervalCoef × commits^intervalExp).
	intervalCoef = 120
	intervalExp  = 0.2
	// minIntervalSeconds is the shortest interval: a history of minutes has fewer.
	minIntervalSeconds = 60

	// intervalsPerSecond is how many intervals go by in a second at speed 1x
	// when the length is automatic.
	intervalsPerSecond = 8.25
	// autoPerCommit is the most seconds an automatic length gives to a commit.
	autoPerCommit = 0.5
	// autoMin is the shortest automatic length.
	autoMin = 10

	// MinSeconds and MaxSeconds are what --duration takes.
	MinSeconds = 10
	MaxSeconds = 600
)

// Timeline is the cut of a history in equal slices of calendar time.
type Timeline struct {
	// First is the committer time of the first commit, in Unix seconds.
	First int64
	// Size is the length of an interval in seconds.
	Size uint64
	// Count is the number of intervals.
	Count int
	// Of holds the interval of each commit, in replay order. It never goes down: a commit that
	// goes back in time falls in the interval of the one before.
	Of []int
}

// Cut cuts a history in intervals. It needs at least one commit.
//
// There are round(120 × commits^0.2) intervals, from 240 to 660, each of at
// least 60 seconds, so the history of a few minutes has fewer. The time of a
// commit is its committer time. All the arithmetic on times is unsigned, so
// that times at the ends of the range of int64 cannot overflow.
func Cut(commits []history.Commit) Timeline {
	first := commits[0].CTime
	last := first
	for i := range commits {
		last = max(last, commits[i].CTime)
	}
	want := wantedIntervals(len(commits))
	span := uint64(last) - uint64(first) // modular: right for last >= first
	size := max(uint64(minIntervalSeconds), ceilDiv(span, uint64(want)))
	count := int(min(uint64(want), span/size+1))

	t := Timeline{First: first, Size: size, Count: count, Of: make([]int, len(commits))}
	current := 0
	for i := range commits {
		if c := commits[i].CTime; c > first {
			current = max(current, int(min(uint64(count-1), (uint64(c)-uint64(first))/size)))
		}
		t.Of[i] = current
	}
	return t
}

// wantedIntervals is the number of intervals for a number of commits.
//
// The power and the product are each converted to float64 on their own, as
// in replay.AutoSeconds, so that the compiler cannot fuse an operation into a
// neighbour, which would change the last bit on some platforms.
func wantedIntervals(commits int) int {
	power := float64(math.Pow(float64(commits), intervalExp))
	n := math.Round(float64(intervalCoef * power))
	return int(min(max(n, minIntervals), maxIntervals))
}

// ceilDiv is a divided by b, rounded up, for b above zero.
func ceilDiv(a, b uint64) uint64 {
	q := a / b
	if a%b != 0 {
		q++
	}
	return q
}

// Length is what --duration says: a number of seconds, or auto.
type Length struct {
	Auto    bool
	Seconds float64
}

// ParseLength reads --duration: auto, or a number of seconds from 10 to 600.
func ParseLength(s string) (Length, error) {
	text := strings.TrimSpace(s)
	if strings.EqualFold(text, "auto") {
		return Length{Auto: true}, nil
	}
	bad := fmt.Errorf("--duration must be auto, or a number of seconds from %d to %d, not %q", MinSeconds, MaxSeconds, truncate(s, 40))
	if text == "" {
		return Length{}, bad
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || v < MinSeconds || v > MaxSeconds {
		return Length{}, bad
	}
	return Length{Seconds: v}, nil
}

// Resolve gives the length in seconds at speed 1x for a history cut in the
// given number of intervals, with the given number of commits.
//
// Automatic: intervals / 8.25 seconds, at most half a second for each commit,
// then at least 10 seconds, rounded to a whole second. It is not the length
// of the terminal: here a short history needs more time, since each change is
// seen on its way.
func (l Length) Resolve(intervals, commits int) float64 {
	if !l.Auto {
		return l.Seconds
	}
	s := float64(float64(intervals) / intervalsPerSecond)
	s = min(s, float64(autoPerCommit*float64(commits)))
	s = max(s, autoMin)
	return math.Round(s)
}

// truncate shortens a text for a message.
func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// AutoSeconds is the length of the show that --duration auto gives for these commits.
func AutoSeconds(commits []history.Commit) float64 {
	return Length{Auto: true}.Resolve(Cut(commits).Count, len(commits))
}
