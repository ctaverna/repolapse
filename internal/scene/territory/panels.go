package territory

import (
	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/scene"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// The optional panels are the city's: the billboard of the busiest authors
// and the calendar of the year. They stand in a strip under the header, the
// calendar on the left and the billboard on the right, and the map takes the
// rows below.
const (
	// minPanelScreen is the narrowest screen with a billboard, as in the
	// city; minMapRows the fewest rows the map keeps: below that the panels
	// are left out.
	minPanelScreen = 60
	minMapRows     = 8
)

// panels is where the panels go, in cells.
type panels struct {
	rows int // rows of the strip, 0 when there are no panels

	cal                            skyline.CalMode
	calX, calY                     int
	barW                           int
	board                          bool
	boardX, boardY, boardN, boardW int
}

// panelLayout places the panels for the screen size and the panels asked for.
func (m *Map) panelLayout() panels {
	var p panels
	y0 := 0
	if m.hud.Has(Header) {
		y0 = 1
	}
	w := m.w
	if m.hud.Has(Board) && w >= minPanelScreen {
		p.board = true
		p.boardW = min(34, max(24, w/4))
		p.boardX, p.boardY = w-p.boardW-1, y0
	}
	if m.hud.Has(Calendar) {
		room := w - 1
		if p.board {
			room = p.boardX - 2
		}
		switch {
		case room >= skyline.CalMatrixWidth:
			p.cal = skyline.CalMatrix
		case room >= skyline.CalBarWidth(skyline.CalMinBar):
			p.cal = skyline.CalBar
			p.barW = min(53, room-skyline.CalBarWidth(0))
		}
		p.calX, p.calY = 0, y0
	}
	calRows := 0
	switch p.cal {
	case skyline.CalMatrix:
		calRows = skyline.CalMatrixRows
	case skyline.CalBar:
		calRows = 1
	}
	if p.board {
		p.boardN = scene.BoardSize(m.h)
	}
	boardRows := 0
	if p.board {
		boardRows = p.boardN + 3 // the frame, and the row for an author not on it
	}
	p.rows = max(calRows, boardRows)
	if p.rows > 0 {
		p.rows++ // a row of space before the map
	}
	if m.h-y0-p.rows < minMapRows {
		return panels{}
	}
	return p
}

// drawPanels draws the calendar and the billboard.
func (m *Map) drawPanels(g *cell.Grid, p panels) {
	if p.cal != skyline.CalNone && m.calendar != nil {
		m.calendar.Draw(g, p.cal, p.calX, p.calY, p.barW)
	}
	if p.board {
		cur, n := "", 0
		if c := m.Current(); c != nil {
			cur, n = c.Author, m.counts[m.aidx[c.Author]]
		}
		g.Fill(p.boardX, p.boardY+p.boardN+2, p.boardW, 1, background)
		skyline.DrawBoard(g, p.boardX, p.boardY, p.boardN, p.boardW, "TOP AUTHORS", m.Authors(p.boardN), m.color, cur, n)
	}
}

// color is the colour of an author by name.
func (m *Map) color(name string) cell.RGB {
	if i, ok := m.aidx[name]; ok {
		return m.colors[i]
	}
	return skyline.UnknownAuthor()
}
