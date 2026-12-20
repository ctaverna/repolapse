package scene

import (
	"fmt"
	"strings"
)

// Panels says which panels are drawn over the picture. Every style has the
// same panels, with the same names, so that --hud means the same thing for
// all of them.
type Panels uint8

const (
	// Header: the rows on top, with the name of the repository, the date and
	// the counts.
	Header Panels = 1 << iota
	// Board: the billboard of the busiest authors.
	Board
	// Calendar: where the replay is in the year, as a matrix of days or, on a
	// narrow screen, a bar of weeks.
	Calendar
	// Ticker: the last row, with the commit on show.
	Ticker
	// Summary: the panel with the totals, shown while the last picture is
	// held after the replay.
	Summary
	// AllPanels is every panel.
	AllPanels = Header | Board | Calendar | Ticker | Summary
	// DefaultPanels is what is drawn when nothing is asked for.
	DefaultPanels = Header | Board | Calendar | Ticker
)

// BoardSize is the number of authors on the billboard on a screen h rows
// high, the same for every style: 3 on a small screen, up to 8 on a tall one.
func BoardSize(h int) int { return min(8, max(3, (h-10)/5)) }

// PanelNames are the names of the panels, in the order of their bits.
var PanelNames = []string{"header", "board", "calendar", "ticker", "summary"}

// Has tells whether all of the panels in q are on.
func (p Panels) Has(q Panels) bool { return p&q == q }

// ParsePanels reads a list such as "header,board", or "all", or "none".
func ParsePanels(list string) (Panels, error) {
	bits, err := ParseList(list, "panel", PanelNames)
	return Panels(bits), err
}

// ParseList reads a list of names, such as "trees,traffic", into bits: the
// first name is bit 0, the next bit 1, and so on. "all" is every name and
// "none" (or nothing) is none. An unknown name is an error that says what
// the list is of (what) and lists the valid names.
func ParseList(list, what string, names []string) (uint32, error) {
	var bits uint32
	for _, raw := range strings.Split(list, ",") {
		name := strings.ToLower(strings.TrimSpace(raw))
		switch name {
		case "all":
			bits |= 1<<len(names) - 1
			continue
		case "none", "":
			continue
		}
		found := false
		for i, n := range names {
			if n == name {
				bits |= 1 << i
				found = true
				break
			}
		}
		if !found {
			return 0, fmt.Errorf("unknown %s %q: use all, none, %s", what, raw, strings.Join(names, ", "))
		}
	}
	return bits, nil
}
