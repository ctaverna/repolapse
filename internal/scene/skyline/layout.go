package skyline

import "github.com/ctaverna/repolapse/internal/scene"

// Layout is the geometry of the screen, in character cells. It decides how
// many floors the tallest building may have, which is what the camera needs
// to know.
type Layout struct {
	W, H int

	// Ticker is the row of the commit ticker (the last row), -1 without it.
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
	// Calendar is the form of the calendar, CalRows the rows it takes, CalW
	// the width of the bar of weeks, CalBW the width of its panel and
	// CalX, CalY its place. It stands at the top right when the billboard is
	// not there and the header keeps its room, and under the header
	// otherwise.
	Calendar CalMode
	CalRows  int
	CalW     int
	CalBW    int
	CalX     int
	CalY     int
	CalRight bool
	// Legacy is the geometry of the plain output: the tall header of the
	// first version, no avenue, one lane. It is kept so that the numbers of
	// the plain output do not change.
	Legacy bool
	// BoardN is the number of authors on the billboard, BoardW its width.
	BoardN, BoardW int
	// Header is the number of rows of the header: 3 (the name, the date and
	// the news), or 0 without it.
	Header int
	// TopArea is the last row of the header.
	TopArea int
	// Top is the first row buildings may use.
	Top int
	// MaxFloors is the tallest a building may be, in floors; one row is kept
	// for roofs and antennas.
	MaxFloors int
}

// PlainLayout is the geometry of the plain output: 120 by 40.
var PlainLayout = newLayout(120, 40, layoutOpts{legacy: true, board: true})

// headerRows is the number of rows of the whole header: the name, the date and
// the news.
const headerRows = 3

type layoutOpts struct {
	legacy   bool // the geometry of the plain output
	avenue   bool // an avenue of trees, when the screen is tall enough
	board    bool // the billboard of authors
	calendar bool // the calendar of the year
	traffic  bool // vehicles: the street has a lane for each way, and not a thin pavement
	header   bool // the header: the name, the date, the size and the news
	ticker   bool // the last row, with the commit on show
}

// NewLayout computes the geometry of a w by h screen, with an avenue of trees
// between the towers and the street when the screen is tall enough, and the
// billboard of authors.
func NewLayout(w, h int) Layout {
	return newLayout(w, h, layoutOpts{avenue: true, board: true, calendar: true, traffic: true, header: true, ticker: true})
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
	// The plain output always has the ticker and the header, so that its
	// numbers do not change.
	tickerRows := 1
	l.Ticker = h - 1
	if !o.ticker && !o.legacy {
		tickerRows, l.Ticker = 0, -1
	}
	l.LabelRows = 2
	l.Street = 1
	if o.traffic && !o.legacy && h >= 24 {
		l.Street = 2
	}
	l.Ground = h - tickerRows - l.LabelRows - l.Street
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
		// The plain output keeps its old billboard, so that its numbers of
		// floors do not change.
		l.BoardN = scene.BoardSize(h)
		if o.legacy {
			l.BoardN = max(3, min(10, h-20))
		}
	}
	l.BoardW = min(34, max(24, w/4))
	if o.legacy {
		l.Big = w >= 98 && h >= 30
		header := 3
		if l.Big {
			header = 5
		}
		l.TopArea = 1 + header + 1
	}
	l.Header = headerRows
	if !o.header && !o.legacy {
		l.Header = 0
	}
	if !o.legacy {
		l.TopArea = l.Header - 1
	}
	l.placeCalendar(w, h, o)
	// The board and the caption area also need room above the buildings.
	l.Top = l.TopArea + 2
	if o.board {
		l.Top = max(l.Top, l.BoardN+3)
	}
	if l.Calendar != CalNone {
		l.Top = max(l.Top, l.CalY+l.CalRows+1)
	}
	l.MaxFloors = max(2, l.Base-l.Top)
	return l
}

// headerMin is the width the header must keep when the calendar stands beside it.
const headerMin = 44

// placeCalendar chooses the form and the place of the calendar. The panels
// are put in the first place that fits, in this order: the matrix at the top
// right (when the billboard is not there), the matrix under the header, the
// bar under the header. (A bar is narrow enough to stand under the header
// whenever a matrix would not fit beside it, so it is never put at the right.)
func (l *Layout) placeCalendar(w, h int, o layoutOpts) {
	if !o.calendar || o.legacy || h < 24 {
		return
	}
	boardW := 0
	if o.board && w >= minBoardScreen {
		boardW = min(l.BoardW, w-4)
	}
	// Under the header the calendar has the room left of the billboard.
	under := w - 4
	if boardW > 0 {
		under = w - boardW - 5
	}
	matrixBW, barBW := CalMatrixWidth, CalBarWidth
	right := w - headerMin - 4 // the width of a panel at the top right
	set := func(mode CalMode, rows, bar int, isRight bool) {
		l.Calendar, l.CalRows, l.CalW, l.CalRight = mode, rows, bar, isRight
		l.CalBW = matrixBW
		if mode == CalBar {
			l.CalBW = barBW(bar)
		}
		if isRight {
			l.CalX, l.CalY = w-l.CalBW-1, 0
		} else {
			l.CalX, l.CalY = 0, l.Header
		}
	}
	switch {
	case boardW == 0 && right >= matrixBW:
		set(CalMatrix, calMatrixRows, 0, true)
	case under >= calCols:
		set(CalMatrix, calMatrixRows, 0, false)
	case under-7 >= calMinBar:
		set(CalBar, 1, min(calCols, under-7), false)
	}
}
