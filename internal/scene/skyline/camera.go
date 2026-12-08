package skyline

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// The camera is the scale: how many files make one floor. It only ever grows
// (the camera pulls back, never forward), by at most 25% from one frame to
// the next, and it is kept in hundredths of a file so that the arithmetic is
// done with integers.
//
// Below four files per floor the scale moves in quarters, from four up in
// whole numbers. These values are exact in floating point, so that anyone
// checking the plain output with floating-point division, files / scale,
// gets the same floors as the integer arithmetic here.
//
// The camera only decides the scale. How the pull-back looks (the buildings
// shrinking together, steadily and without a caption) is up to the renderer.
const (
	// initialScale is one file per floor.
	initialScale = 100
	// fitMargin: when the tallest building would not fit, the target scale
	// is the first round value at which it fills this share of the height.
	fitMargin = 0.8
	// settleShare: a pull-back whose cause has gone settles when the tallest
	// building would fill at most this share of the height at the current scale.
	settleShare = 0.8

	// stepMin is the pace of a pull-back, per frame, for a building that
	// just fits; stepMax is the pace for a city that overflows badly.
	stepMin = 1.05
	stepMax = 1.12
	// overflowGain turns how much the city overflows into a faster pull-back.
	overflowGain = 0.5
	// maxStep is the largest step the contract allows.
	maxStep = 1.25

	// quarterLimit is the scale below which the camera moves in quarters.
	quarterLimit   = 400
	quarterQuantum = 25
	wholeQuantum   = 100

	// zoomMemory is how many frames after a pull-back it is still reported.
	zoomMemory = 8
)

// nice is the list of round scales, in files per floor, that the camera
// settles on: 1, 2, 3, 4, 5, 6, 8, 10, 12, 15, 20, 25, 30, 40, ... Only whole
// numbers are kept.
var nice = buildNice()

func buildNice() []int {
	// Tenths of the multipliers 1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8.
	mult := []int{10, 12, 15, 20, 25, 30, 40, 50, 60, 80}
	seen := map[int]bool{}
	var out []int
	pow := 1
	for e := 0; e <= 8; e++ {
		for _, m := range mult {
			if v := m * pow; v%10 == 0 && !seen[v/10] {
				seen[v/10] = true
				out = append(out, v/10)
			}
		}
		pow *= 10
	}
	sort.Ints(out)
	return out
}

// niceAtLeast returns the first round scale that is at least need, or the
// largest one.
func niceAtLeast(need float64) int {
	for _, v := range nice {
		if float64(v) >= need {
			return v
		}
	}
	return nice[len(nice)-1]
}

// FormatScale writes a scale given in hundredths: 100 is "1", 125 is "1.25".
func FormatScale(hundredths int) string {
	if hundredths%100 == 0 {
		return strconv.Itoa(hundredths / 100)
	}
	s := fmt.Sprintf("%.2f", float64(hundredths)/100)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// MaxFloors is the height, in floors, that buildings must fit in.
func (c *City) MaxFloors() int { return c.maxFloors }

// Scale is the current scale in hundredths of a file per floor.
func (c *City) Scale() int { return c.scale }

// ScaleTarget is the scale the camera is pulling back to.
func (c *City) ScaleTarget() int { return c.target }

// Floors is the height of a building in floors at the current scale.
func (c *City) Floors(b *Building) int {
	if b.Files <= 0 {
		return 0
	}
	return (b.Files*100 + c.scale - 1) / c.scale
}

// Zooming reports whether the camera is still pulling back.
func (c *City) Zooming() bool { return c.scale < c.target }

// ZoomFrom is the scale at which the latest pull-back started, in hundredths,
// or 0 when there has been none for a while.
func (c *City) ZoomFrom() int { return c.zoomFrom }

// ZoomProgress says how far the latest pull-back has come, from 0 (just
// started) to 1 (arrived), measured on a logarithmic scale because that is
// how the eye sees a zoom. It is 1 when there is no pull-back.
func (c *City) ZoomProgress() float64 {
	if c.zoomFrom == 0 || c.target <= c.zoomFrom {
		return 1
	}
	p := math.Log(float64(c.scale)/float64(c.zoomFrom)) / math.Log(float64(c.target)/float64(c.zoomFrom))
	return math.Min(1, math.Max(0, p))
}

func (c *City) tallest() int {
	t := 0
	for _, b := range c.buildings {
		t = max(t, b.Files)
	}
	return t
}

// initScale frames the city that already exists when the replay starts in
// the middle of a history.
func (c *City) initScale() {
	tallest := c.tallest()
	if tallest*100 > c.scale*c.maxFloors {
		need := float64(tallest) / (float64(c.maxFloors) * fitMargin)
		c.scale = niceAtLeast(need) * 100
		c.target = c.scale
	}
}

// updateScale moves the camera: it pulls back, never forward, so that the
// tallest building fits.
func (c *City) updateScale(frame int) {
	mf := c.maxFloors
	tallest := c.tallest()
	switch {
	case tallest*100 > c.target*mf:
		need := float64(tallest) / (float64(mf) * fitMargin)
		c.target = max(c.target, niceAtLeast(need)*100)
	case c.scale < c.target && float64(tallest*100) <= float64(c.scale*mf)*settleShare:
		// The spike that started the pull-back is gone (say, 581 time-zone
		// files added and deleted the next day): settle on the next round
		// scale instead of going all the way.
		c.target = c.scale
		for _, v := range nice {
			if v*100 >= c.scale {
				c.target = v * 100
				break
			}
		}
	}

	if c.scale < c.target && c.zoomFrom == 0 {
		c.zoomFrom, c.zoomStart = c.scale, frame
	}
	if c.scale < c.target {
		overflow := float64(tallest*100) / float64(c.scale*mf)
		step := stepMin
		if overflow > stepMin {
			step = math.Min(stepMax, stepMin+(overflow-stepMin)*overflowGain)
		}
		// Never close the whole gap in one frame: a pull-back always spans
		// several frames.
		step = math.Min(step, math.Max(stepMin, math.Sqrt(float64(c.target)/float64(c.scale))))
		q := wholeQuantum
		if c.scale < quarterLimit {
			q = quarterQuantum
		}
		next := int(float64(c.scale)*step) / q * q
		if next <= c.scale {
			next = c.scale + q
		}
		c.scale = min(next, c.target)
		c.zoomEnd = frame
	} else if c.zoomFrom != 0 && frame-c.zoomEnd > zoomMemory {
		c.zoomFrom = 0
	}
}
