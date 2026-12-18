package skyline

import (
	"math"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
)

// The season is the time of the year of the commit on show, as a day of the
// year that moves toward the date of the commit by a few days a frame, the
// short way round. A history of many years then turns the seasons at a pace
// the eye can follow, and a jump of the date never makes the picture jump.
const (
	// seasonDays is the most the season moves in one frame, in days.
	seasonDays = 8.0
	// snapDays and snapFrames: a date that stays more than snapDays from the
	// season for snapFrames frames in a row is a real jump of the history (a
	// few commits far apart), and the season goes there at once instead of
	// running through the seasons in between. A single odd date, from a
	// rebase or a merge, does not count.
	snapDays   = 40.0
	snapFrames = 3
	// seasonHalfWidth is the distance, in days, at which a season's weight
	// has fallen to nothing.
	seasonHalfWidth = 95.0
)

// Days of the year at which each season is at its fullest (northern
// hemisphere).
const (
	springPeak = 110.0
	summerPeak = 200.0
	autumnPeak = 290.0
	winterPeak = 15.0
)

type seasonState struct {
	set bool
	doy float64 // eased day of the year, 0 <= doy < 365
	far int     // frames in a row in which the date was far from doy
}

// Weights tells how much each season is in force: four numbers from 0 to 1
// that add to 1 and change smoothly through the year.
type Weights struct {
	Spring, Summer, Autumn, Winter float64
}

// dayOf is the day of the year of a date such as "2005-06-15", from 0.
func dayOf(date string) (float64, bool) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 0, false
	}
	return float64(t.YearDay() - 1), true
}

// yearDist is the signed distance in days from a to b on the circle of the
// year, in (-182.5, 182.5].
func yearDist(a, b float64) float64 {
	d := math.Mod(b-a, 365)
	if d > 182.5 {
		d -= 365
	}
	if d <= -182.5 {
		d += 365
	}
	return d
}

func weightAt(doy, peak float64) float64 {
	d := math.Abs(yearDist(doy, peak))
	if d >= seasonHalfWidth {
		return 0
	}
	return 0.5 * (1 + math.Cos(math.Pi*d/seasonHalfWidth))
}

// weightsAt gives the weights of the seasons on a day of the year.
func weightsAt(doy float64) Weights {
	w := Weights{
		Spring: weightAt(doy, springPeak),
		Summer: weightAt(doy, summerPeak),
		Autumn: weightAt(doy, autumnPeak),
		Winter: weightAt(doy, winterPeak),
	}
	sum := w.Spring + w.Summer + w.Autumn + w.Winter
	if sum <= 0 {
		return Weights{Summer: 1}
	}
	return Weights{w.Spring / sum, w.Summer / sum, w.Autumn / sum, w.Winter / sum}
}

// updateSeason moves the season toward the date of the commit on show.
func (c *City) updateSeason() {
	cm := c.Featured()
	if cm == nil {
		return
	}
	target, ok := dayOf(cm.Date)
	if !ok {
		return
	}
	s := &c.season
	if !s.set {
		s.set, s.doy = true, target
		return
	}
	d := yearDist(s.doy, target)
	if math.Abs(d) > snapDays {
		s.far++
		if s.far >= snapFrames {
			s.doy, s.far = target, 0
			return
		}
	} else {
		s.far = 0
	}
	s.doy = math.Mod(s.doy+math.Max(-seasonDays, math.Min(seasonDays, d))+365, 365)
}

// Season gives how much each season is in force now. Before the first commit
// it is midsummer.
func (c *City) Season() Weights {
	if !c.season.set {
		return Weights{Summer: 1}
	}
	return weightsAt(c.season.doy)
}

var (
	springLeaf = cell.RGB{R: 150, G: 205, B: 110}
	summerLeaf = cell.RGB{R: 40, G: 140, B: 60}
	autumnLeaf = cell.RGB{R: 222, G: 112, B: 40}
	branchWood = cell.RGB{R: 112, G: 92, B: 84}
	trunkWood  = cell.RGB{R: 104, G: 70, B: 40}
	blossom    = cell.RGB{R: 244, G: 166, B: 200}
	snowWhite  = cell.RGB{R: 240, G: 245, B: 255}
)

// leafColor is the colour of foliage now. shade is a stable number from 0 to
// 1 that makes each tree a little different.
func (w Weights) leafColor(shade float64) cell.RGB {
	mix := func(f func(cell.RGB) uint8) uint8 {
		return uint8(math.Round(w.Spring*float64(f(springLeaf)) + w.Summer*float64(f(summerLeaf)) +
			w.Autumn*float64(f(autumnLeaf)) + w.Winter*float64(f(branchWood))))
	}
	base := cell.RGB{
		R: mix(func(c cell.RGB) uint8 { return c.R }),
		G: mix(func(c cell.RGB) uint8 { return c.G }),
		B: mix(func(c cell.RGB) uint8 { return c.B }),
	}
	return cell.Lerp(base, cell.RGB{R: 255, G: 255, B: 255}, shade*0.18)
}

// leafCover is the share of a crown that still has leaves: all of it until
// the cold begins, none at the height of winter.
func (w Weights) leafCover() float64 {
	return math.Max(0, math.Min(1, 1-1.6*w.Winter))
}
