package replay

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// Pace is the way screen time is shared among the commits.
type Pace string

const (
	// PaceCommits gives each commit the same screen time, with a bonus for a
	// silence of more than seven days (skyline.Schedule).
	PaceCommits Pace = "commits"
	// PaceTime makes screen time follow the committer times, with a limit on
	// long silences (skyline.ScheduleTime).
	PaceTime Pace = "time"
	// PaceAuto chooses between the two for a history. It is never in a Timing.
	PaceAuto Pace = "auto"
)

// Paces lists the values --pace takes, as they are written in messages.
var Paces = []Pace{PaceCommits, PaceTime, PaceAuto}

// ParsePace reads a pace as the command line and the address of the web
// player give it, in any case and with surrounding spaces. An empty text is
// the empty Pace, which stands for the default.
func ParsePace(s string) (Pace, error) {
	switch p := Pace(strings.ToLower(strings.TrimSpace(s))); p {
	case "", PaceCommits, PaceTime, PaceAuto:
		return p, nil
	}
	return "", fmt.Errorf("unknown pace %q: use %s, %s or %s", s, PaceCommits, PaceTime, PaceAuto)
}

// Duration is the length of a replay as the user gives it: a number of
// seconds, or Auto to take the length from the history.
type Duration struct {
	Seconds float64
	Auto    bool
}

// ParseDuration reads a length: a number of seconds or the word auto, in any
// case and with surrounding spaces. It only reads the text: whether a number
// is positive, finite or within a limit is the caller's to check.
func ParseDuration(s string) (Duration, error) {
	t := strings.ToLower(strings.TrimSpace(s))
	if t == "auto" {
		return Duration{Auto: true}, nil
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return Duration{}, fmt.Errorf("%q is neither a number of seconds nor auto", s)
	}
	return Duration{Seconds: v}, nil
}

// Pacing is what the user asked for: how screen time is shared and how long
// the replay is. The zero value asks for the default.
type Pacing struct {
	// Pace is commits, time or auto; empty is the pace of DefaultPacing.
	Pace Pace
	// Duration is the length in seconds, used when AutoDuration is false.
	// Zero with AutoDuration false is the length of DefaultPacing.
	Duration     float64
	AutoDuration bool
}

// DefaultPacing is the pacing of a replay that gives neither a pace nor a
// length. It is the one place the program's defaults are held.
var DefaultPacing = Pacing{Pace: PaceAuto, AutoDuration: true}

// Timing is a resolved pacing: a number of frames and one of two paces. The
// zero Pace is commits.
type Timing struct {
	Frames int
	Pace   Pace
}

// Schedule returns, for every frame, how many commits have been applied by
// the end of it, with the schedule of the pace.
func (t Timing) Schedule(commits []history.Commit) []int {
	if t.Pace == PaceTime {
		return skyline.ScheduleTime(commits, t.Frames)
	}
	return skyline.Schedule(commits, t.Frames)
}

// Resolved is a pacing turned into a Timing for one history.
type Resolved struct {
	Timing
	// Seconds is the length, without the frames in which the last picture is
	// held.
	Seconds float64
	// AutoDuration and AutoPace tell which of the two came from auto.
	AutoDuration, AutoPace bool
}

// Resolve turns the pacing into frames and a pace for a history, which is the
// one left after the window and the filters. It cannot fail: every step has a
// result for a history of at least one commit.
func (p Pacing) Resolve(h *history.History, fps int) Resolved {
	if p.Pace == "" {
		p.Pace = DefaultPacing.Pace
	}
	if !p.AutoDuration && p.Duration == 0 {
		p.Duration = DefaultPacing.Duration
		p.AutoDuration = DefaultPacing.AutoDuration
	}
	var r Resolved
	if r.AutoDuration = p.AutoDuration; r.AutoDuration {
		r.Seconds = AutoSeconds(h.Commits)
	} else {
		r.Seconds = p.Duration
	}
	r.Frames = FrameCount(r.Seconds, fps)
	if r.AutoPace = p.Pace == PaceAuto; r.AutoPace {
		r.Pace = AutoPace(h.Commits, r.Seconds)
	} else {
		r.Pace = p.Pace
	}
	return r
}

// The formula of the automatic length: seconds = autoCoef × W^autoWeeksExp ×
// N^autoCommitsExp, with W the active weeks and N the commits.
const (
	autoCoef, autoWeeksExp, autoCommitsExp = 5.2, 0.25, 0.12
	// autoPerCommit is the most seconds for each commit. It only matters
	// between 21 and about 40 commits.
	autoPerCommit = 0.5
	// autoMin and autoMax are the shortest and the longest automatic length,
	// in seconds.
	autoMin, autoMax = 10, 120
	// secondsPerWeek is the length of a week as counted for the active weeks:
	// weeks of 604,800 seconds from the Unix epoch, in UTC.
	secondsPerWeek = 604800
)

// AutoSeconds is the length, in whole seconds, that a history gets from
// --duration auto: at most autoPerCommit for each commit, then from autoMin to
// autoMax, in this order. It is a function of the committer times alone, so it
// is the same on every run and every platform. It needs at least one commit.
func AutoSeconds(commits []history.Commit) float64 {
	n := float64(len(commits))
	w := float64(activeWeeks(commits))
	// Each product is converted on its own so that the compiler may not fuse
	// an operation into a neighbour, which would change the last bit on some
	// platforms.
	s := float64(autoCoef * float64(math.Pow(w, autoWeeksExp)) * float64(math.Pow(n, autoCommitsExp)))
	s = min(s, float64(autoPerCommit*n))
	s = min(max(s, autoMin), autoMax)
	return math.Round(s)
}

// activeWeeks counts the weeks, from the epoch in UTC, with at least one
// commit.
func activeWeeks(commits []history.Commit) int {
	weeks := make(map[int64]struct{})
	for i := range commits {
		weeks[floorDiv(commits[i].CTime, secondsPerWeek)] = struct{}{}
	}
	return len(weeks)
}

// floorDiv is a divided by b, rounded down, for b above zero. Negative times
// fall in the right week, and it cannot overflow.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// The rule of the automatic pace.
const (
	// autoPaceFPS is the frames for each second of the resolved length on
	// which the rule measures the time schedule, whatever --fps says, so that
	// the choice does not depend on it.
	autoPaceFPS = 12
	// autoStillMax is the most still frames, as a share of all the frames,
	// that the time schedule may have for time to be chosen. A still frame is
	// one, after the first, in which no commit is applied.
	autoStillMax = 0.50
	// autoBurstMax is the most commits, as a share of all, that the busiest
	// frame of the time schedule may hold for time to be chosen.
	autoBurstMax = 0.05
)

// AutoPace chooses commits or time for a history that is shown for seconds
// seconds: time when, on the schedule time would give, no more than
// autoStillMax of the frames are still and the busiest frame holds no more
// than autoBurstMax of the commits. It needs at least one commit.
func AutoPace(commits []history.Commit, seconds float64) Pace {
	sched := skyline.ScheduleTime(commits, FrameCount(seconds, autoPaceFPS))
	still, busiest, prev := 0, 0, 0
	for f, applied := range sched {
		if f > 0 && applied == prev {
			still++
		}
		busiest = max(busiest, applied-prev)
		prev = applied
	}
	return pickPace(float64(still)/float64(len(sched)), float64(busiest)/float64(len(commits)))
}

// pickPace is the rule: time when the still frames and the busiest frame are
// each within their limit, as shares, and commits otherwise.
func pickPace(stillShare, burstShare float64) Pace {
	if stillShare <= autoStillMax && burstShare <= autoBurstMax {
		return PaceTime
	}
	return PaceCommits
}
