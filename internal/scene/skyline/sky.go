package skyline

import (
	"math"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
)

// The sky follows the time of day of the commits on show. At full speed a
// frame applies a dozen commits or more, made at all hours, and showing the
// sky of the last one makes it strobe. So the sky has a clock of its own,
// which runs toward the time of day of a commit just ahead of it, and which
// is never allowed to change the sky's colour by more than skyLimit in a
// frame. Night and noon have a constant colour, so the clock crosses them at
// once; dawn and dusk take a second or so.
const (
	// skyDrift is how far ahead of the clock, in hours, the commit it runs
	// toward is preferred to be.
	skyDrift = 0.12
	// skyLimit is the most the luminance of the zenith or of the horizon may
	// change in one frame, on a scale of 0 to 255.
	skyLimit = 8.0
	// skyStep is the size of the steps, in hours, in which the clock looks
	// for how far it may go.
	skyStep = 0.02
	// seasonStep is the most sunrise and sunset move in one frame, in hours:
	// the seasons change gradually too (1972 to 1974 is July to January).
	seasonStep = 0.1
	// timeCost weighs a difference of clock, in hours, against a difference
	// of sky, when choosing which commit to show.
	timeCost = 4.0
)

type sky struct {
	set  bool
	hour float64  // the sky's clock, in hours, 0 <= hour < 24
	sr   float64  // sunrise, in hours
	ss   float64  // sunset, in hours
	zen  cell.RGB // current colours, kept to be read by drawing
	hor  cell.RGB
}

type skyStop struct {
	elevation float64
	zenith    cell.RGB
	horizon   cell.RGB
}

// skyTable has the colours of the sky by hours from sunrise or sunset
// (negative at night).
var skyTable = []skyStop{
	{-12.0, cell.RGB{R: 5, G: 7, B: 24}, cell.RGB{R: 16, G: 20, B: 50}},
	{-1.7, cell.RGB{R: 5, G: 7, B: 24}, cell.RGB{R: 16, G: 20, B: 50}},
	{-0.8, cell.RGB{R: 26, G: 26, B: 72}, cell.RGB{R: 96, G: 56, B: 100}},
	{0.0, cell.RGB{R: 58, G: 66, B: 136}, cell.RGB{R: 240, G: 132, B: 84}},
	{0.9, cell.RGB{R: 76, G: 124, B: 200}, cell.RGB{R: 236, G: 186, B: 140}},
	{2.0, cell.RGB{R: 52, G: 120, B: 214}, cell.RGB{R: 150, G: 200, B: 240}},
	{12.0, cell.RGB{R: 46, G: 112, B: 210}, cell.RGB{R: 150, G: 200, B: 240}},
}

// skyColors gives the zenith and horizon colours for an elevation.
func skyColors(e float64) (zen, hor cell.RGB) {
	for i := 0; i+1 < len(skyTable); i++ {
		a, b := skyTable[i], skyTable[i+1]
		if e <= b.elevation {
			t := math.Max(0, math.Min(1, (e-a.elevation)/(b.elevation-a.elevation)))
			return cell.Lerp(a.zenith, b.zenith, t), cell.Lerp(a.horizon, b.horizon, t)
		}
	}
	last := skyTable[len(skyTable)-1]
	return last.zenith, last.horizon
}

// mod24 is hour modulo 24, in 0..24.
func mod24(h float64) float64 {
	h = math.Mod(h, 24)
	if h < 0 {
		h += 24
	}
	return h
}

// circ is the signed difference between two clock hours, in (-12, 12].
func circ(d float64) float64 { return mod24(d+12) - 12 }

// sunTimes gives rough sunrise and sunset, in local clock time, for a mid
// northern latitude with summer time: about 5:25 to 20:25 in June, and 7:25
// to 16:50 in December. An unreadable date counts as midsummer.
func sunTimes(date string) (sr, ss float64) {
	doy := 172
	if t, err := time.Parse("2006-01-02", date); err == nil {
		doy = t.YearDay()
	}
	c := math.Cos(2 * math.Pi * float64(doy-172) / 365)
	return 6.4 - 1.0*c, 18.6 + 1.8*c
}

// elevation is the hours since sunrise or until sunset by day, whichever is
// less, and minus the hours of darkness by night.
func elevation(hour, sr, ss float64) float64 {
	hour = mod24(hour)
	if sr <= hour && hour <= ss {
		return math.Min(hour-sr, ss-hour)
	}
	return -math.Min(mod24(sr-hour), mod24(hour-ss))
}

// daylight is how much of the day there is, from 0 (night) to 1.
func daylight(e float64) float64 { return math.Max(0, math.Min(1, (e+0.8)/2.0)) }

func luminance(c cell.RGB) float64 {
	return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
}

// lum is the luminance of the zenith and of the horizon at a clock hour,
// for the given sunrise and sunset.
func lum(hour, sr, ss float64) (z, o float64) {
	zen, hor := skyColors(elevation(hour, sr, ss))
	return luminance(zen), luminance(hor)
}

// updateSky moves the sky and chooses the commit on show, given the commits
// lo up to hi (exclusive) that this frame applied. last is true on the final
// frame of the replay and after it.
func (c *City) updateSky(lo, hi int, last bool) {
	if hi <= 0 {
		return
	}
	cs := c.commits
	s := &c.sky

	var pick = -1
	var target float64
	switch {
	case last:
		pick = hi - 1
		target = cs[pick].Hour
	case hi > lo:
		from := s.hour
		if !s.set {
			from = cs[lo].Hour
		}
		// The commit just ahead of the sky's clock in the day; of equals, the
		// latest.
		best, bestCost := lo, math.Inf(1)
		for i := lo; i < hi; i++ {
			if cost := math.Abs(circ(cs[i].Hour - from - skyDrift)); cost <= bestCost {
				best, bestCost = i, cost
			}
		}
		target = cs[best].Hour
	default:
		pick = hi - 1
		if c.featured >= 0 {
			pick = c.featured
		}
		target = cs[pick].Hour
	}

	ref := pick
	if ref < 0 {
		ref = hi - 1
	}
	sr, ss := sunTimes(cs[ref].Date)
	if !s.set {
		s.set, s.hour, s.sr, s.ss = true, mod24(target), sr, ss
	} else {
		// The luminance before this frame. The limit counts the whole change
		// of the frame.
		z0, o0 := lum(s.hour, s.sr, s.ss)
		oldSr, oldSs := s.sr, s.ss
		s.sr += math.Max(-seasonStep, math.Min(seasonStep, sr-s.sr))
		s.ss += math.Max(-seasonStep, math.Min(seasonStep, ss-s.ss))
		// The clock moves with the sun, so that the season changing never
		// changes the colour of the sky by itself: only the clock does.
		s.hour = mod24(s.hour + s.followSun(oldSr, oldSs))
		s.hour = s.advance(target, z0, o0, last)
	}

	if pick < 0 {
		// Of the commits of this frame, the one whose time of day looks most
		// like the sky's now; of equals, the latest.
		z0, o0 := lum(s.hour, s.sr, s.ss)
		best, bestCost := lo, math.Inf(1)
		for i := lo; i < hi; i++ {
			z, o := lum(cs[i].Hour, s.sr, s.ss)
			cost := math.Abs(z-z0) + math.Abs(o-o0) + timeCost*math.Abs(circ(cs[i].Hour-s.hour))
			if cost <= bestCost {
				best, bestCost = i, cost
			}
		}
		pick = best
	}
	c.featured = pick
	s.zen, s.hor = skyColors(elevation(s.hour, s.sr, s.ss))
}

// followSun is how far the clock must move so that the sky keeps the same
// colour when sunrise and sunset move from the old times to the current ones:
// the clock keeps its distance from the nearer of the two.
func (s *sky) followSun(oldSr, oldSs float64) float64 {
	h := mod24(s.hour)
	var nearSunrise bool
	if oldSr <= h && h <= oldSs {
		nearSunrise = h-oldSr <= oldSs-h
	} else {
		nearSunrise = mod24(oldSr-h) <= mod24(h-oldSs)
	}
	if nearSunrise {
		return s.sr - oldSr
	}
	return s.ss - oldSs
}

// advance moves the clock toward a target hour, as far as it can go without
// the luminance of the zenith or of the horizon moving more than skyLimit
// away from z0 and o0.
//
// The clock only runs forward. A target that is a little behind (less than
// six hours) is waited for: running back and forth is what makes a sky
// flicker. Once the replay is over (back is true) it may settle backward onto
// the last commit.
func (s *sky) advance(target, z0, o0 float64, back bool) float64 {
	fwd := mod24(target - s.hour)
	if fwd > 18 { // a little behind
		if !back {
			return s.hour
		}
		fwd -= 24
	}
	if math.Abs(fwd) < 1e-6 {
		return mod24(target)
	}
	step := skyStep
	if fwd < 0 {
		step = -skyStep
	}
	moved := fwd // always make some progress
	if math.Abs(step) < math.Abs(fwd) {
		moved = step
	}
	for math.Abs(moved) < math.Abs(fwd) {
		next := moved + step
		if math.Abs(next) > math.Abs(fwd) {
			next = fwd
		}
		z, o := lum(s.hour+next, s.sr, s.ss)
		if math.Abs(z-z0) > skyLimit || math.Abs(o-o0) > skyLimit {
			break
		}
		moved = next
	}
	return mod24(s.hour + moved)
}

// SkyHour is the clock of the sky, in hours.
func (c *City) SkyHour() float64 { return c.sky.hour }

// Sun gives sunrise and sunset for the season on show, in hours.
func (c *City) Sun() (sunrise, sunset float64) { return c.sky.sr, c.sky.ss }

// SkyColors gives the colours at the top of the sky and at the horizon.
func (c *City) SkyColors() (zenith, horizon cell.RGB) { return c.sky.zen, c.sky.hor }

// SkyLuminance gives the luminance of those two colours, from 0 to 255.
func (c *City) SkyLuminance() (zenith, horizon float64) {
	return luminance(c.sky.zen), luminance(c.sky.hor)
}

// Daylight is how much daylight there is in the sky now: 0 at night, 1 by
// day.
func (c *City) Daylight() float64 {
	return daylight(elevation(c.sky.hour, c.sky.sr, c.sky.ss))
}

// Featured is the commit on show: the one the clock, the ticker and the
// billboard refer to. It is nil before the first commit.
func (c *City) Featured() *history.Commit {
	if c.featured < 0 {
		return nil
	}
	return &c.commits[c.featured]
}
