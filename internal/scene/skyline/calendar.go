package skyline

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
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
	// calEase is the share of the distance the cursor covers in a frame, and
	// calMinStep the least it moves, in days.
	calEase    = 0.12
	calMinStep = 0.4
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
	off    int               // the weekday of the 1st of January: the blank cells before it
	pos    float64           // the day of the year the cursor has reached, eased toward target
	target int               // the day of the year of the last commit applied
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

// cellOfDay is the cell of a day of the year, counted from 0.
func (y *calYear) cellOfDay(day int) int {
	return day + y.off // column*7 + row, as day+off is the place counted by days
}

// year builds the calendar of a year, with the cursor on the first day when
// fromStart is true and on the date of now otherwise.
func (d *calData) year(now time.Time, fromStart bool) *calYear {
	y := &calYear{year: now.Year()}
	for i := range y.count {
		y.count[i] = -1
	}
	jan1 := time.Date(y.year, 1, 1, 0, 0, 0, 0, time.UTC)
	y.off = int(jan1.Weekday())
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
	y.target = now.YearDay() - 1
	if !fromStart {
		y.pos = float64(y.target)
	}
	y.today = y.cellOfDay(int(y.pos))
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
//
// The dates of the commits come in jumps of days or weeks, at the pace of the
// commits and not of the frames. The cursor of the calendar is eased toward
// the date instead: it moves a share of the distance each frame, so the
// calendar fills as a sweep and not by steps.
func (c *City) updateCalendar() {
	stepCalendar(c.calData, &c.cal, &c.calFar, c.fps, c.Current())
}

// stepCalendar moves a calendar to the last commit applied, as described at
// updateCalendar. far counts the frames in a row with a commit of another
// year.
func stepCalendar(d *calData, cal **calYear, far *int, fps int, cm *history.Commit) {
	if cm == nil || d == nil {
		return
	}
	now, ok := parseDay(cm.Date)
	if !ok {
		return
	}
	if *cal == nil {
		*cal = d.year(now, false)
		return
	}
	y := *cal
	if now.Year() != y.year {
		*far++
		if *far >= max(3, fps/4) {
			// A new year: the calendar is empty and the cursor sweeps from
			// the 1st of January to the date.
			*cal, *far = d.year(now, true), 0
			y = *cal
		}
	} else {
		*far = 0
		y.target = max(y.target, now.YearDay()-1)
	}
	if gap := float64(y.target) - y.pos; gap > 0 {
		y.pos = math.Min(float64(y.target), y.pos+math.Max(calMinStep, gap*calEase))
	}
	y.today = y.cellOfDay(int(y.pos))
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
	drawCal(g, c.calData, c.cal, l.Calendar, l.CalX, l.CalY, l.CalW)
}

// drawCal draws a calendar in a form at x, y; barW is the number of columns
// of the bar of weeks.
func drawCal(g *cell.Grid, d *calData, y *calYear, mode CalMode, x0, y0, barW int) {
	if mode == CalNone || y == nil || d == nil {
		return
	}
	switch mode {
	case CalMatrix:
		glass(g, x0, y0, CalMatrixWidth, calMatrixRows)
		g.Text(x0+2, y0, fmt.Sprintf("%d", y.year), dimInk, nil)
		for col := 0; col < y.cols; col++ {
			for r := 0; r < 4; r++ {
				top := y.dayColor(col*7+2*r, d.dayScale)
				bottom := calOff
				if 2*r+1 < 7 {
					bottom = y.dayColor(col*7+2*r+1, d.dayScale)
				}
				g.Put(x0+2+col, y0+1+r, '▀', top, &bottom)
			}
		}
	case CalBar:
		n := barW
		glass(g, x0, y0, CalBarWidth(n), 1)
		g.Text(x0+2, y0, fmt.Sprintf("%d", y.year), dimInk, nil)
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
				if lvl := calLevel(sum, d.weekScale*float64(to-from)); lvl > 0 {
					col = calGreens[lvl-1]
				} else {
					col = calPassed
				}
			}
			g.Put(x0+7+j, y0, '█', col, nil)
		}
	}
}

// The sizes of the calendar's panel: the matrix takes CalMatrixRows rows and
// CalMatrixWidth columns; a bar of n weeks takes one row and CalBarWidth(n)
// columns; CalMinBar is the narrowest bar worth drawing.
const (
	CalMatrixRows  = calMatrixRows
	CalMatrixWidth = calCols + 4
	CalMinBar      = calMinBar
)

// CalBarWidth is the width of the panel of a bar of n weeks.
func CalBarWidth(n int) int { return n + 9 }

// CalendarPanel is the calendar panel on its own, for the scenes other than the
// city: the same matrix or bar, with the same rules.
type CalendarPanel struct {
	data *calData
	y    *calYear
	far  int
	fps  int
}

// NewCalendarPanel makes the calendar of a history.
func NewCalendarPanel(commits []history.Commit, fps int) *CalendarPanel {
	dates := make([]string, len(commits))
	for i := range commits {
		dates[i] = commits[i].Date
	}
	return &CalendarPanel{data: newCalData(dates), fps: max(1, fps)}
}

// Update moves the calendar to the last commit applied. It is called once a
// frame.
func (k *CalendarPanel) Update(cm *history.Commit) { stepCalendar(k.data, &k.y, &k.far, k.fps, cm) }

// Draw draws the calendar in a form at x, y; barW is the number of weeks of
// a bar.
func (k *CalendarPanel) Draw(g *cell.Grid, mode CalMode, x, y, barW int) {
	drawCal(g, k.data, k.y, mode, x, y, barW)
}
