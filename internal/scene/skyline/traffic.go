package skyline

import (
	"math"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
)

// The traffic on the street is the commits: each commit sends a vehicle
// across the screen, in the colour of its author. A commit that touches many
// files is a truck. A commit that adds more files than it removes drives to
// the right, the others to the left.
const (
	// crossSeconds is how long a vehicle takes to cross the screen.
	crossSeconds = 5.0
	// maxVehicles is the most vehicles on the street at once.
	maxVehicles = 24
	// entryGap is how far, as a fraction of the street, a vehicle must have
	// driven before another may enter behind it.
	entryGap = 0.07
	// truckFiles is the number of changed files from which a commit is a
	// truck.
	truckFiles = 12
)

type vehicle struct {
	spawn int // frame at which it entered
	dir   int // +1 drives right, -1 drives left
	truck bool
	color cell.RGB
}

// length is the width of the vehicle in columns.
func (v vehicle) length() int {
	if v.truck {
		return 5
	}
	return 3
}

// spawnVehicle sends a vehicle for the commit, if there is room for it.
func (c *City) spawnVehicle(cm *history.Commit, frame int) {
	if len(c.traffic) >= maxVehicles {
		return
	}
	adds, dels := 0, 0
	for _, ch := range cm.Changes {
		switch ch.Status {
		case 'A':
			adds++
		case 'D':
			dels++
		}
	}
	dir := -1
	if adds > dels {
		dir = 1
	}
	cross := framesFor(crossSeconds, c.fps)
	for _, o := range c.traffic {
		if o.dir == dir && float64(frame-o.spawn)/float64(cross) < entryGap {
			return
		}
	}
	c.traffic = append(c.traffic, vehicle{
		spawn: frame,
		dir:   dir,
		truck: len(cm.Changes) >= truckFiles,
		color: c.Color(cm.Author),
	})
}

// moveTraffic removes the vehicles that have left the street.
func (c *City) moveTraffic(frame int) {
	cross := framesFor(crossSeconds, c.fps)
	kept := c.traffic[:0]
	for _, v := range c.traffic {
		if frame-v.spawn <= cross {
			kept = append(kept, v)
		}
	}
	c.traffic = kept
}

// Vehicles is the number of vehicles on the street.
func (c *City) Vehicles() int { return len(c.traffic) }

// drawTraffic draws the vehicles on the street row.
func (c *City) drawTraffic(g *cell.Grid, frame int) {
	if !c.scenes.Has(Traffic) {
		return
	}
	cross := float64(framesFor(crossSeconds, c.fps))
	night := c.Daylight() < 0.5
	for _, v := range c.traffic {
		p := math.Min(1, float64(frame-v.spawn)/cross)
		n := v.length()
		span := float64(g.W + n)
		var x int
		if v.dir > 0 {
			x = int(p*span) - n
		} else {
			x = int(float64(g.W) - p*span)
		}
		body, front := "▄▄▖", x+n
		switch {
		case v.truck && v.dir > 0:
			body = "▄▄▄▄▟"
		case v.truck:
			body = "▙▄▄▄▄"
		case v.dir < 0:
			body = "▗▄▄"
		}
		if v.dir < 0 {
			front = x - 1
		}
		y := c.layout.Lane(v.dir)
		g.Text(x, y, body, v.color, nil)
		if night {
			g.Put(front, y, '·', headlight, nil)
		}
	}
}
