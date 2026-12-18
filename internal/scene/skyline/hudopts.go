package skyline

import (
	"fmt"
	"strings"
)

// HUD says which panels are drawn over the picture. The header and the ticker
// are always there.
type HUD uint8

const (
	// Board: the billboard of the busiest authors.
	Board HUD = 1 << iota
	// Summary: the panel with the totals, shown while the last picture is
	// held after the replay.
	Summary
	// Calendar: where the replay is in the year, as a matrix of days or, on a
	// narrow screen, a bar of weeks.
	Calendar
	// Details: the panel under the name of the repository, with the date and
	// the clock, the size of the city and the news. Without it the header is
	// the first row alone, with no dark panel behind it.
	Details
	// AllHUD is every panel.
	AllHUD = Board | Summary | Calendar | Details
	// DefaultHUD is what is drawn when nothing is asked for.
	DefaultHUD = Board | Calendar | Details
)

// Has tells whether all of the panels in p are on.
func (h HUD) Has(p HUD) bool { return h&p == p }

// ParseHUD reads a list such as "board,summary", or "all", or "none".
func ParseHUD(list string) (HUD, error) {
	var h HUD
	for _, name := range strings.Split(list, ",") {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "all":
			h |= AllHUD
		case "none", "":
		case "board":
			h |= Board
		case "summary":
			h |= Summary
		case "calendar":
			h |= Calendar
		case "details":
			h |= Details
		default:
			return 0, fmt.Errorf("unknown panel %q: use all, none, board, calendar, details or summary", name)
		}
	}
	return h, nil
}

// SetHUD chooses which panels are drawn. Without the board the towers have
// the rows it took.
func (c *City) SetHUD(h HUD) {
	c.hud = h
	c.SetLayout(c.rawLayout)
}
