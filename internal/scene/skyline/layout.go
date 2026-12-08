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
	// Big is true when the screen is large enough for the large date.
	Big bool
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
var PlainLayout = NewLayout(120, 40)

// NewLayout computes the geometry of a w by h screen.
func NewLayout(w, h int) Layout {
	l := Layout{W: w, H: h}
	l.Ticker = h - 1
	l.LabelRows = 2
	l.Ground = h - 2 - l.LabelRows
	l.Base = l.Ground - 1
	l.Big = w >= 98 && h >= 30
	l.BoardN = max(3, min(10, h-20))
	l.BoardW = min(34, max(24, w/4))
	header := 3
	if l.Big {
		header = 5
	}
	l.TopArea = 1 + header + 1
	// The board and the caption area also need room above the buildings.
	l.Top = max(l.TopArea+2, l.BoardN+3)
	l.MaxFloors = max(2, l.Base-l.Top)
	return l
}
