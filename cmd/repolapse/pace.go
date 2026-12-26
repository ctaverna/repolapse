package main

import (
	"flag"
	"io"
	"math"
	"strconv"

	"github.com/ctaverna/repolapse/internal/replay"
)

// durationValue is the --duration flag: a number of seconds or auto.
type durationValue replay.Duration

func (d *durationValue) String() string {
	if d.Auto {
		return "auto"
	}
	return strconv.FormatFloat(d.Seconds, 'g', -1, 64)
}

func (d *durationValue) Set(s string) error {
	v, err := replay.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = durationValue(v)
	return nil
}

// paceFlags adds --pace and --duration. The function it returns, called after
// the flags are parsed, checks --pace and gives what was asked for. Whether a
// number of seconds is positive is for the caller to check, with its message.
func paceFlags(fs *flag.FlagSet) func() (replay.Pacing, error) {
	d := durationValue{Seconds: replay.DefaultPacing.Duration, Auto: replay.DefaultPacing.AutoDuration}
	fs.Var(&d, "duration", "length of the replay in `seconds`, or auto to take it from the history\n"+
		"(the picture held at the end is not counted)")
	pace := fs.String("pace", "", "how screen time is shared among the commits: commits (the same for each, with a bonus for long\n"+
		"silences), time (follows the dates, with a limit on silences) or auto (time when it gives a lively\n"+
		"picture, else commits) (default "+string(replay.DefaultPacing.Pace)+")")
	return func() (replay.Pacing, error) {
		p, err := replay.ParsePace(*pace)
		if err != nil {
			return replay.Pacing{}, err
		}
		return replay.Pacing{Pace: p, Duration: d.Seconds, AutoDuration: d.Auto}, nil
	}
}

// validDuration tells whether the number of seconds of a pacing can be used:
// positive and finite. auto always can.
func validDuration(p replay.Pacing) bool {
	return p.AutoDuration || (p.Duration > 0 && !math.IsInf(p.Duration, 0))
}

// reportPacing says, on one line, the length and the pace that were resolved
// and which of them came from auto. It does nothing when neither did.
func reportPacing(stderr io.Writer, r replay.Resolved) {
	if !r.AutoDuration && !r.AutoPace {
		return
	}
	line := "replay: " + strconv.FormatFloat(r.Seconds, 'g', -1, 64) + " s"
	if r.AutoDuration {
		line += " (auto)"
	}
	line += ", pace by " + string(r.Pace)
	if r.AutoPace {
		line += " (auto)"
	}
	printf(stderr, "%s\n", line)
}
