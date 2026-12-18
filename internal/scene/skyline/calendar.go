package skyline

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
)

// The calendar shows where the replay is in the year. At full width it is a
// matrix like the one of a GitHub profile: a column for each week, a row for
// each day, Sunday on top, with the days of the year that have gone by
// coloured by how many commits were made in them. On a narrow screen it is a
// bar of weeks, one row high. Each year starts again with an empty calendar
// that fills as the year goes by. The days before the first commit of the
// history and after the last one are not part of the replay, and are drawn
// off.

// CalMode is the form the calendar takes.
type CalMode uint8

const (
	// CalNone: no room for a calendar.
	CalNone CalMode = iota
	// CalBar: a bar of weeks, one row high.
	CalBar
	// CalMatrix: weeks by days, with the year above it.
	CalMatrix
)

const (
	// calCols is the most weeks a year can span.
	calCols = 54
	// calMatrixRows is the rows of the matrix: the year, then seven days in
	// half blocks.
	calMatrixRows = 5
	// calMinBar is the narrowest bar worth drawing, in columns.
	calMinBar = 12
)

// Colours of the calendar.
var (
	calGreens = [4]cell.RGB{{R: 14, G: 68, B: 41}, {R: 0, G: 109, B: 50}, {R: 38, G: 166, B: 65}, {R: 57, G: 211, B: 83}}
	calPassed = cell.RGB{R: 58, G: 64, B: 80} // a day gone by with no commit
	calFuture = cell.RGB{R: 30, G: 34, B: 48} // a day to come, in the replay
	calOff    = cell.RGB{R: 14, G: 16, B: 26} // outside the replay
	calToday  = cell.RGB{R: 255, G: 255, B: 255}
)

// calData is what the history says about its days: it is made once.
type calData struct {
	days        map[string]int
	weeks       map[[2]int]int // commits by year and week column
	first, last string         // first and last date of the history
	dayScale    float64        // commits in a day that count as a very busy day
	weekScale   float64        // the same for a week
}

// calYear is the calendar of one year, ready to draw. A cell is a day:
// index = column*7 + row.
type calYear struct {
	year   int
	cols   int
	count  [calCols * 7]int  // commits that day; -1 for a cell that is not a day
	on     [calCols * 7]bool // the day is in the replay
	week   [calCols]int      // commits in the week
	weekOn [calCols]bool     // some day of the week is in the replay
	today  int               // the cell of the date on show
}

// calPos is the column and row of a date in the matrix of its year.
func calPos(t time.Time) (col, row int) {
	jan1 := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	idx := t.YearDay() - 1 + int(jan1.Weekday())
	return idx / 7, idx % 7
}

func parseDay(date string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", date)
	return t, err == nil
}

// percentile90 is the value 90% of the numbers are not above, at least 1.
func percentile90(v []int) float64 {
	if len(v) == 0 {
		return 1
	}
	sort.Ints(v)
	return math.Max(1, float64(v[min(len(v)-1, len(v)*9/10)]))
}

func newCalData(dates []string) *calData {
	d := &calData{days: map[string]int{}, weeks: map[[2]int]int{}}
	for _, s := range dates {
		t, ok := parseDay(s)
		if !ok {
			continue
		}
		d.days[s]++
		col, _ := calPos(t)
		d.weeks[[2]int{t.Year(), col}]++
		if d.first == "" || s < d.first {
			d.first = s
		}
		if s > d.last {
			d.last = s
		}
	}
	var dv, wv []int
	for _, n := range d.days {
		dv = append(dv, n)
	}
	for _, n := range d.weeks {
		wv = append(wv, n)
	}
	d.dayScale, d.weekScale = percentile90(dv), percentile90(wv)
	return d
}

// year builds the calendar of a year for the date on show.
func (d *calData) year(now time.Time) *calYear {
	y := &calYear{year: now.Year()}
	for i := range y.count {
		y.count[i] = -1
	}
	jan1 := time.Date(y.year, 1, 1, 0, 0, 0, 0, time.UTC)
	for t := jan1; t.Year() == y.year; t = t.AddDate(0, 0, 1) {
		col, row := calPos(t)
		i := col*7 + row
		s := t.Format("2006-01-02")
		y.count[i] = d.days[s]
		y.on[i] = s >= d.first && s <= d.last
		y.week[col] += d.days[s]
		y.weekOn[col] = y.weekOn[col] || y.on[i]
		y.cols = col + 1
	}
	col, row := calPos(now)
	y.today = col*7 + row
	return y
}

// level is how busy a count is on a scale of 1 to 4, against a scale.
func calLevel(n int, scale float64) int {
	if n <= 0 {
		return 0
	}
	r := math.Min(1, float64(n)/scale)
	return 1 + int(math.Min(3, math.Sqrt(r)*3.999))
}

// updateCalendar keeps the calendar of the year on show. It follows the last
// commit applied and not the commit on show, which jumps from one frame to
// the next among the commits of the frame, and it only goes forward within
// a year. A commit of another year, as in a rebase or a merge, changes the
// year only when it stays that way for a few frames, so the matrix does not
// flicker.
func (c *City) updateCalendar() {
	cm := c.Current()
	if cm == nil || c.calData == nil {
		return
	}
	now, ok := parseDay(cm.Date)
	if !ok {
		return
	}
	if c.cal == nil {
		c.cal = c.calData.year(now)
		return
	}
	if now.Year() != c.cal.year {
		c.calFar++
		if c.calFar >= max(3, c.fps/4) {
			c.cal, c.calFar = c.calData.year(now), 0
		}
		return
	}
	c.calFar = 0
	col, row := calPos(now)
	c.cal.today = max(c.cal.today, col*7+row)
}

// dayColor is the colour of a day of the matrix.
func (y *calYear) dayColor(i int, scale float64) cell.RGB {
	switch {
	case y.count[i] < 0:
		return calOff
	case !y.on[i]:
		return calOff
	case i == y.today:
		return calToday
	case i > y.today:
		return calFuture
	}
	if lvl := calLevel(y.count[i], scale); lvl > 0 {
		return calGreens[lvl-1]
	}
	return calPassed
}

// drawCalendar draws the calendar under the header.
func (c *City) drawCalendar(g *cell.Grid) {
	l := c.layout
	if l.Calendar == CalNone || c.cal == nil {
		return
	}
	y := c.cal
	switch l.Calendar {
	case CalMatrix:
		glass(g, 0, headerRows, 2+y.cols+2, calMatrixRows)
		g.Text(2, headerRows, fmt.Sprintf("%d", y.year), dimInk, nil)
		for col := 0; col < y.cols; col++ {
			for r := 0; r < 4; r++ {
				top := y.dayColor(col*7+2*r, c.calData.dayScale)
				bottom := calOff
				if 2*r+1 < 7 {
					bottom = y.dayColor(col*7+2*r+1, c.calData.dayScale)
				}
				g.Put(2+col, headerRows+1+r, '▀', top, &bottom)
			}
		}
	case CalBar:
		n := l.CalW
		glass(g, 0, headerRows, 2+5+n+2, 1)
		g.Text(2, headerRows, fmt.Sprintf("%d", y.year), dimInk, nil)
		todayCol := y.today / 7
		for j := 0; j < n; j++ {
			from, to := j*y.cols/n, (j+1)*y.cols/n
			if to <= from {
				to = from + 1
			}
			var sum int
			on := false
			for col := from; col < min(to, y.cols); col++ {
				sum += y.week[col]
				on = on || y.weekOn[col]
			}
			col := calOff
			switch {
			case !on:
			case from > todayCol:
				col = calFuture
			case from <= todayCol && todayCol < to:
				col = calToday
			default:
				if lvl := calLevel(sum, c.calData.weekScale*float64(to-from)); lvl > 0 {
					col = calGreens[lvl-1]
				} else {
					col = calPassed
				}
			}
			g.Put(7+j, headerRows, '█', col, nil)
		}
	}
}
