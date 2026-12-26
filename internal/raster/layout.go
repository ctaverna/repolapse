// Package raster turns the grid of characters of a replay into pixels, for
// the files `repolapse terminal -o` writes. It draws block and line characters as
// rectangles, as the web player does, and every other character with a
// built-in font.
//
// Only the command line imports this package, so that the font stays out of
// the web build.
package raster

import "fmt"

// The limits of the size of a picture.
const (
	// MinCols and MinRows are the fewest cells a picture may have.
	MinCols, MinRows = 80, 24
	// MaxSide is the longest side, in pixels.
	MaxSide = 3840
	// minCellHeight is the lowest a cell may be, in pixels.
	minCellHeight = 16
	// rowsOnShortSide is how many cells fit on the shorter side of the picture.
	rowsOnShortSide = 45
)

// MinWidth and MinHeight are the smallest picture, in pixels: the fewest cells
// at the smallest cell.
const (
	MinWidth  = MinCols * minCellHeight / 2
	MinHeight = MinRows * minCellHeight
)

// Layout is how a picture of Width by Height pixels is cut in cells: the size
// of a cell, the number of cells, and the margins that centre the grid.
type Layout struct {
	Width, Height int
	// CellW and CellH are the size of a cell in pixels; CellW is half of CellH.
	CellW, CellH int
	// Cols and Rows are the number of cells.
	Cols, Rows int
	// MarginX and MarginY are the black space left of and above the grid. The
	// space right of and below it is the same, or one pixel more.
	MarginX, MarginY int
}

// NewLayout cuts a picture of width by height pixels in cells: the cell height
// is the shorter side divided by 45, rounded down to an even number and never
// below 16, and the cell width is half of it. A size that gives fewer than
// 80x24 cells, or has a side above 3840, is refused with a message that says
// the limit.
func NewLayout(width, height int) (Layout, error) {
	if width < 1 || height < 1 {
		return Layout{}, fmt.Errorf("the size %dx%d is not valid: both sides must be at least 1 pixel", width, height)
	}
	if width > MaxSide || height > MaxSide {
		return Layout{}, fmt.Errorf("the size %dx%d is too large: a side can be at most %d pixels", width, height, MaxSide)
	}
	ch := min(width, height) / rowsOnShortSide
	ch = max(ch&^1, minCellHeight)
	l := Layout{Width: width, Height: height, CellH: ch, CellW: ch / 2}
	l.Cols, l.Rows = width/l.CellW, height/l.CellH
	if l.Cols < MinCols || l.Rows < MinRows {
		return Layout{}, fmt.Errorf("the size %dx%d gives %dx%d cells: at least %dx%d cells are needed (%dx%d pixels)",
			width, height, l.Cols, l.Rows, MinCols, MinRows, MinWidth, MinHeight)
	}
	l.MarginX = (width - l.Cols*l.CellW) / 2
	l.MarginY = (height - l.Rows*l.CellH) / 2
	return l, nil
}
