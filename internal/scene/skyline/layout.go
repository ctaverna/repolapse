package skyline

// Layout is the geometry of the screen, in character cells. It decides how
// many floors the tallest building may have, which is what the camera needs
// to know.
type Layout struct {
	W, H int

	// Ticker is the row of the commit ticker (the last row).
	Ticker int
	// LabelRows is the number of rows under the street for building names.
	LabelRows int
	// Ground is the row of the street; Base the row of the lowest floor.
	Ground, Base int
	// Street is the number of rows of the street: 2 when there is an avenue,
	// one lane for each way, otherwise 1. Ground is its first row.
	Street int
	// Avenue is the number of rows between the lowest floor and the street:
	// the lawn and the row of trees. It is 0 on small screens, and in the
	// plain output.
	Avenue int
	// Big is true when the screen is large enough for the large date. Only
	// the legacy geometry has it.
	Big bool
	// Calendar is the form of the calendar under the header, CalRows the rows
	// it takes and CalW the width of the bar of weeks.
	Calendar CalMode
	CalRows  int
	CalW     int
	// Legacy is the geometry of the plain output: the tall header of the
	// first version, no avenue, one lane. It is kept so that the numbers of
	// the plain output do not change.
	Legacy bool
	// BoardN is the number of authors on the billboard, BoardW its width.
	BoardN, BoardW int
	// TopArea is the number of rows taken by the header.
	TopArea int
	// Top is the first row buildings may use.
	Top int
	// MaxFloors is the tallest a building may be, in floors; one row is kept
	// for roofs and antennas.
	MaxFloors int
}

// PlainLayout is the geometry of the plain output: 120 by 40.
var PlainLayout = newLayout(120, 40, layoutOpts{legacy: true, board: true})

// headerRows is the number of rows of the header: the name, the date and the
// news.
const headerRows = 3

type layoutOpts struct {
	legacy   bool // the geometry of the plain output
	avenue   bool // an avenue of trees, when the screen is tall enough
	board    bool // the billboard of authors
	calendar bool // the calendar of the year
}

// NewLayout computes the geometry of a w by h screen, with an avenue of trees
// between the towers and the street when the screen is tall enough, and the
// billboard of authors.
func NewLayout(w, h int) Layout {
	return newLayout(w, h, layoutOpts{avenue: true, board: true, calendar: true})
}

// Lane is the row where vehicles driving the given way (+1 right, -1 left)
// are drawn: the near lane for the ones driving right.
func (l Layout) Lane(dir int) int {
	if dir > 0 {
		return l.Ground + l.Street - 1
	}
	return l.Ground
}

// with is the same screen with other choices of what to draw.
func (l Layout) with(o layoutOpts) Layout {
	o.legacy = l.Legacy
	return newLayout(l.W, l.H, o)
}

func newLayout(w, h int, o layoutOpts) Layout {
	l := Layout{W: w, H: h, Legacy: o.legacy}
	l.Ticker = h - 1
	l.LabelRows = 2
	l.Street = 1
	if o.avenue && !o.legacy && h >= 24 {
		l.Street = 2
	}
	l.Ground = h - 1 - l.LabelRows - l.Street
	if o.avenue && !o.legacy {
		switch {
		case h >= 30:
			l.Avenue = 3
		case h >= 24:
			l.Avenue = 2
		}
	}
	l.Base = l.Ground - 1 - l.Avenue
	if o.board {
		l.BoardN = max(3, min(10, h-20))
	}
	l.BoardW = min(34, max(24, w/4))
	if o.legacy {
		l.Big = w >= 98 && h >= 30
		header := 3
		if l.Big {
			header = 5
		}
		l.TopArea = 1 + header + 1
	} else {
		l.TopArea = headerRows - 1
	}
	// The calendar goes under the header, to the left of the billboard.
	if o.calendar && !o.legacy && h >= 24 {
		avail := w - 4
		if o.board && w >= minBoardScreen {
			avail = w - min(l.BoardW, w-4) - 5
		}
		switch {
		case avail >= calCols:
			l.Calendar, l.CalRows = CalMatrix, calMatrixRows
		case avail-7 >= calMinBar:
			l.Calendar, l.CalRows, l.CalW = CalBar, 1, min(calCols, avail-7)
		}
	}
	// The board and the caption area also need room above the buildings.
	l.Top = l.TopArea + 2
	if o.board {
		l.Top = max(l.Top, l.BoardN+3)
	}
	if l.Calendar != CalNone {
		l.Top = max(l.Top, headerRows+l.CalRows+1)
	}
	l.MaxFloors = max(2, l.Base-l.Top)
	return l
}
