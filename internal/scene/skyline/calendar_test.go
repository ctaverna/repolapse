package skyline

import (
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
)

func dayOn(s string) time.Time {
	t, _ := parseDay(s)
	return t
}

func TestCalPosPutsSundayOnTop(t *testing.T) {
	// 2023-01-01 was a Sunday: column 0, row 0. 2021-01-01 was a Friday.
	if col, row := calPos(dayOn("2023-01-01")); col != 0 || row != 0 {
		t.Errorf("2023-01-01 at %d,%d", col, row)
	}
	if col, row := calPos(dayOn("2021-01-01")); col != 0 || row != 5 {
		t.Errorf("2021-01-01 at %d,%d", col, row)
	}
	if col, row := calPos(dayOn("2021-01-03")); col != 1 || row != 0 {
		t.Errorf("the first Sunday of 2021 at %d,%d", col, row)
	}
	// A leap year starting on a Saturday (2000) spans 54 weeks.
	if y := newCalData(nil).year(dayOn("2000-06-01"), false); y.cols != 54 {
		t.Errorf("2000 has %d columns, want 54", y.cols)
	}
	if y := newCalData(nil).year(dayOn("2023-06-01"), false); y.cols != 53 {
		t.Errorf("2023 has %d columns, want 53", y.cols)
	}
}

func TestDaysOutsideTheReplayAreOff(t *testing.T) {
	d := newCalData([]string{"2005-03-10", "2005-03-10", "2005-03-12", "2005-09-01"})
	y := d.year(dayOn("2005-04-01"), false)
	idx := func(s string) int { col, row := calPos(dayOn(s)); return col*7 + row }
	if y.on[idx("2005-02-01")] || y.on[idx("2005-10-01")] {
		t.Errorf("days before the first and after the last commit are in the replay")
	}
	if !y.on[idx("2005-03-10")] || !y.on[idx("2005-06-15")] {
		t.Errorf("days of the replay are off")
	}
	if y.count[idx("2005-03-10")] != 2 || y.count[idx("2005-03-11")] != 0 {
		t.Errorf("counts: %d and %d", y.count[idx("2005-03-10")], y.count[idx("2005-03-11")])
	}
	if y.count[len(y.count)-1] != -1 {
		t.Errorf("a cell past the end of the year is a day")
	}
	if got := y.dayColor(idx("2005-02-01"), d.dayScale); got != calOff {
		t.Errorf("a day outside the replay is %v", got)
	}
}

func TestDayColoursFollowTheReplay(t *testing.T) {
	d := newCalData([]string{"2005-03-08", "2005-03-10", "2005-03-12", "2005-03-12", "2005-03-12", "2005-12-20"})
	y := d.year(dayOn("2005-03-11"), false)
	idx := func(s string) int { col, row := calPos(dayOn(s)); return col*7 + row }
	if got := y.dayColor(idx("2005-03-10"), d.dayScale); got == calPassed || got == calFuture || got == calOff {
		t.Errorf("a day with a commit, gone by, is %v", got)
	}
	if got := y.dayColor(idx("2005-03-09"), d.dayScale); got != calPassed {
		t.Errorf("a day with none, gone by, is %v", got)
	}
	if got := y.dayColor(idx("2005-03-11"), d.dayScale); got != calToday {
		t.Errorf("today is %v", got)
	}
	// The day of the busy one has not come: still the colour of the future.
	if got := y.dayColor(idx("2005-03-12"), d.dayScale); got != calFuture {
		t.Errorf("a day to come is %v", got)
	}
}

func TestCalendarStartsAgainEachYear(t *testing.T) {
	c := yearCity("2005-03-10", "2005-07-01", "2006-01-04")
	c.SetLayout(NewLayout(120, 40))
	c.Update(2)
	if c.cal == nil || c.cal.year != 2005 {
		t.Fatalf("calendar %+v", c.cal)
	}
	for f := 3; f <= 12; f++ {
		c.Update(f)
	}
	if c.cal.year != 2006 {
		t.Fatalf("the calendar is still of %d", c.cal.year)
	}
	passed := 0
	for i := 0; i < c.cal.today; i++ {
		if c.cal.on[i] && c.cal.count[i] > 0 {
			passed++
		}
	}
	if passed != 0 {
		t.Errorf("%d days with commits before the 4th of January 2006", passed)
	}
}

func TestCalendarFormFollowsTheWidth(t *testing.T) {
	for _, tc := range []struct {
		w, h int
		want CalMode
	}{
		{120, 40, CalMatrix}, {100, 34, CalMatrix}, {80, 30, CalBar}, {60, 30, CalBar},
		{120, 20, CalNone}, {20, 30, CalNone},
	} {
		if got := NewLayout(tc.w, tc.h).Calendar; got != tc.want {
			t.Errorf("%dx%d: form %d, want %d", tc.w, tc.h, got, tc.want)
		}
	}
	if PlainLayout.Calendar != CalNone {
		t.Errorf("the plain output has a calendar")
	}
	l := NewLayout(120, 40)
	if l.Top < headerRows+l.CalRows+1 {
		t.Errorf("the towers may rise into the calendar: top %d", l.Top)
	}
	// The calendar can be turned off, and the towers get its rows back.
	c := yearCity("2005-07-19")
	c.SetLayout(NewLayout(120, 24))
	with := c.Layout().MaxFloors
	c.SetHUD(DefaultHUD &^ Calendar)
	if c.Layout().Calendar != CalNone || c.Layout().MaxFloors <= with {
		t.Errorf("without the calendar: form %d, floors %d against %d", c.Layout().Calendar, c.Layout().MaxFloors, with)
	}
}

func TestCalendarIsDrawn(t *testing.T) {
	for _, size := range [][2]int{{120, 40}, {80, 30}} {
		c := yearCity("2005-03-10", "2005-07-19", "2005-11-01")
		c.SetLayout(NewLayout(size[0], size[1]))
		c.Update(1)
		c.Update(2)
		g := c.Render(2)
		lines := g.Lines()
		if !strings.Contains(lines[headerRows], "2005") {
			t.Errorf("%v: no year on row %d: %q", size, headerRows, lines[headerRows])
		}
		colours := map[cell.RGB]bool{}
		for y := headerRows; y < headerRows+c.layout.CalRows; y++ {
			for x := 0; x < 60; x++ {
				colours[g.At(x, y).FG] = true
				colours[g.At(x, y).BG] = true
			}
		}
		for _, want := range []cell.RGB{calOff, calFuture, calToday} {
			if !colours[want] {
				t.Errorf("%v: no cell of colour %v in the calendar", size, want)
			}
		}
	}
}

func TestCalendarDoesNotFlickerWithOddDates(t *testing.T) {
	// A commit of the next year in the middle of December, and one that goes
	// back a week: neither changes the year or moves the date back.
	c := yearCity("2005-12-10", "2005-12-20", "2006-01-03", "2005-12-21", "2005-12-12", "2005-12-22")
	c.SetLayout(NewLayout(120, 40))
	last := -1
	for f := 1; f <= 6; f++ {
		c.Update(f)
		if c.cal.year != 2005 {
			t.Fatalf("frame %d: the calendar is of %d", f, c.cal.year)
		}
		if c.cal.today < last {
			t.Fatalf("frame %d: the date went back from cell %d to %d", f, last, c.cal.today)
		}
		last = c.cal.today
	}
}

func TestCalendarGoesToTheTopRightWhenTheBoardIsNotThere(t *testing.T) {
	with := NewLayout(120, 40)
	if with.Calendar != CalMatrix || with.CalRight || with.CalY != headerRows {
		t.Fatalf("with the board: %+v", with)
	}
	c := yearCity("2005-03-10", "2005-07-19")
	c.SetLayout(NewLayout(120, 40))
	c.SetHUD(DefaultHUD &^ Board)
	l := c.Layout()
	if l.Calendar != CalMatrix || !l.CalRight || l.CalY != 0 || l.CalX+l.CalBW > l.W {
		t.Fatalf("without the board: %+v", l)
	}
	c.Update(1)
	c.Update(2)
	g := c.Render(2)
	if !strings.Contains(g.Lines()[0][l.CalX:], "2005") {
		t.Errorf("no year at the top right: %q", g.Lines()[0])
	}
	// The header keeps its room beside the calendar.
	if !strings.Contains(g.Lines()[1], "2005-07-19") || strings.Contains(g.Lines()[1][:l.CalX], "▀") {
		t.Errorf("the header is crowded: %q", g.Lines()[1])
	}
	// The towers rise higher than under the header.
	if l.Top >= with.Top {
		t.Errorf("top %d with the calendar at the right against %d under the header", l.Top, with.Top)
	}
	// Where it does not fit beside the header, it stays under it, then becomes a bar.
	for _, tc := range []struct {
		w     int
		mode  CalMode
		right bool
	}{{120, CalMatrix, true}, {80, CalMatrix, false}, {70, CalMatrix, false}, {50, CalBar, false}} {
		c := yearCity("2005-03-10")
		c.SetLayout(NewLayout(tc.w, 40))
		c.SetHUD(DefaultHUD &^ Board)
		if l := c.Layout(); l.Calendar != tc.mode || l.CalRight != tc.right {
			t.Errorf("width %d: form %d right %v, want %d %v", tc.w, l.Calendar, l.CalRight, tc.mode, tc.right)
		}
	}
}

func TestCalendarCursorSweepsInsteadOfJumping(t *testing.T) {
	// Two commits a quarter of a year apart: the calendar must not jump a
	// quarter at once, but cross it over several frames, never going back.
	c := yearCity("2005-01-05", "2005-04-05")
	c.SetLayout(NewLayout(120, 40))
	c.Update(1)
	c.Update(2)
	last, steps, biggest := c.cal.pos, 0, 0.0
	for f := 3; f <= 80; f++ {
		c.Update(f)
		move := c.cal.pos - last
		if move < 0 {
			t.Fatalf("frame %d: the cursor went back", f)
		}
		if move > 0 {
			steps++
		}
		biggest = max(biggest, move)
		last = c.cal.pos
	}
	if last != float64(c.cal.target) {
		t.Errorf("the cursor stopped at %v, the date is at %d", last, c.cal.target)
	}
	if steps < 8 || biggest > 12 {
		t.Errorf("%d steps, the biggest %v days: that is a jump", steps, biggest)
	}
	// A new year starts from the 1st of January and sweeps to the date.
	c = yearCity("2005-12-20", "2006-02-10")
	for f := 1; f <= 40; f++ {
		c.Update(f)
	}
	if c.cal.year != 2006 || c.cal.pos < 0 || c.cal.pos > float64(c.cal.target) {
		t.Errorf("year %d pos %v target %d", c.cal.year, c.cal.pos, c.cal.target)
	}
}
