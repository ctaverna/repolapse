package main

import (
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
