package territory

import "github.com/ctaverna/repolapse/internal/scene"

// HUD says which panels are drawn over the map: the panels every style has
// (see scene.Panels).
type HUD = scene.Panels

// The panels, as the map names them.
const (
	// Header: the row on top with the name, the date and the counts, and the
	// authors when there is no billboard. Without it the map takes the row.
	Header = scene.Header
	// Board: the billboard of the busiest authors, as in the city.
	Board = scene.Board
	// Calendar: where the replay is in the year, as in the city.
	Calendar = scene.Calendar
	// Ticker: the last row, with the commit on show, as in the city.
	Ticker = scene.Ticker
	// Summary: the panel with the totals, while the last picture is held.
	Summary = scene.Summary
	// AllHUD is every panel.
	AllHUD = scene.AllPanels
	// DefaultHUD is what is drawn when nothing is asked for.
	DefaultHUD = scene.DefaultPanels
)

// ParseHUD reads a list such as "header,board", or "all", or "none".
func ParseHUD(list string) (HUD, error) { return scene.ParsePanels(list) }

// SetHUD chooses which panels are drawn.
func (m *Map) SetHUD(h HUD) {
	m.hud = h
	m.fit(true)
}

// Scenery says which of the extras of the map are drawn: what is there to
// look alive, not to show data. Each shape has its own.
type Scenery uint8

const (
	// Flash: a tile lights up when its file is added or changed (both shapes).
	Flash Scenery = 1 << iota
	// Gaps: the space between the tiles of a treemap.
	Gaps
	// Motion: the forces and the current that move the colonies of a petri
	// dish. Without it a colony stays where it grows.
	Motion
	// Life: what makes a busy colony look alive: its edges wobble, specks
	// of its colour come and go around it, and its rim shines and breathes.
	Life
	// Fade: a tile turns grey as time passes without anyone touching its
	// file, so that what is still worked on stands out (both shapes).
	Fade
	// AllScenery is everything; it is the default.
	AllScenery = Flash | Gaps | Motion | Life | Fade
)

// Has tells whether all of the parts in s are on.
func (s Scenery) Has(parts Scenery) bool { return s&parts == parts }

// sceneryOf lists the extras of a shape, by name.
func sceneryOf(shape Shape) ([]string, []Scenery) {
	if shape == Colony {
		return []string{"motion", "life", "flash", "fade"}, []Scenery{Motion, Life, Flash, Fade}
	}
	return []string{"gaps", "flash", "fade"}, []Scenery{Gaps, Flash, Fade}
}

// SceneryNames are the names of the extras of a shape.
func SceneryNames(shape Shape) []string {
	names, _ := sceneryOf(shape)
	return names
}

// ParseScenery reads a list of the extras of a shape, such as "ripple,halo",
// or "all", or "none".
func ParseScenery(shape Shape, list string) (Scenery, error) {
	names, parts := sceneryOf(shape)
	bits, err := scene.ParseList(list, "scenery", names)
	var s Scenery
	for i, p := range parts {
		if bits&(1<<i) != 0 {
			s |= p
		}
	}
	return s, err
}

// SetScenery chooses which extras are drawn. Like SetHUD it is meant for a
// new map: motion changes where the colonies are.
func (m *Map) SetScenery(s Scenery) {
	m.scenery = s
	m.fit(true)
}
