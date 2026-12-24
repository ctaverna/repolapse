package skyline

import "github.com/ctaverna/repolapse/internal/scene"

// HUD says which panels are drawn over the picture: the panels every style
// has (see scene.Panels).
type HUD = scene.Panels

// The panels, as the city names them.
const (
	// Header: the name of the repository, then the date and the clock, the
	// size of the city and the news, on a dark panel. Without it the towers
	// have the rows.
	Header = scene.Header
	// Board: the billboard of the busiest authors.
	Board = scene.Board
	// Calendar: where the replay is in the year.
	Calendar = scene.Calendar
	// Ticker: the last row, with the commit on show. Without it the street
	// is one row lower.
	Ticker = scene.Ticker
	// Summary: the panel with the totals, while the last picture is held.
	Summary = scene.Summary
	// AllHUD is every panel.
	AllHUD = scene.AllPanels
	// DefaultHUD is what is drawn when nothing is asked for.
	DefaultHUD = scene.DefaultPanels
)

// ParseHUD reads a list such as "board,summary", or "all", or "none".
func ParseHUD(list string) (HUD, error) { return scene.ParsePanels(list) }

// SetHUD chooses which panels are drawn. Without a panel the towers have
// the rows it took.
func (c *City) SetHUD(h HUD) {
	c.hud = h
	c.SetLayout(c.rawLayout)
}
