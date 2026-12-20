package replay

import (
	"fmt"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/scene/territory"
)

// The styles: the ways a history can be shown.
const (
	// StyleSkyline is the city that grows.
	StyleSkyline = "skyline"
	// StyleTreemap is the territory map, with tiles packed in rectangles.
	StyleTreemap = "treemap"
	// StylePetri is the territory map, with colonies that grow in a dish.
	StylePetri = "petri"
)

// Styles lists the styles, the default first.
var Styles = []string{StyleSkyline, StyleTreemap, StylePetri}

// Look is how a replay is drawn: the style, its panels and its scenery.
// The panels are the same for every style; the scenery is each style's own.
type Look struct {
	Style string
	HUD   scene.Panels
	// Scenery is the scenery of the skyline, MapScenery that of the treemap
	// and the petri dish.
	Scenery    skyline.Scenery
	MapScenery territory.Scenery
}

// DefaultLook is the skyline with its default options.
func DefaultLook() Look {
	return Look{Style: StyleSkyline, HUD: scene.DefaultPanels, Scenery: skyline.AllScenery, MapScenery: territory.AllScenery}
}

// IsMap tells whether the look is one of the territory map styles (treemap
// and petri).
func (l Look) IsMap() bool { return l.Style == StyleTreemap || l.Style == StylePetri }

// shape is the shape of a map style.
func (l Look) shape() territory.Shape {
	if l.Style == StylePetri {
		return territory.Colony
	}
	return territory.Blocks
}

// SceneryNames are the names --scenery takes for a style.
func SceneryNames(style string) []string {
	switch style {
	case StyleTreemap:
		return territory.SceneryNames(territory.Blocks)
	case StylePetri:
		return territory.SceneryNames(territory.Colony)
	}
	return skyline.SceneryNames
}

// ParseLook reads a style and its lists of panels and scenery, as the
// command line and the address of the web player give them. An empty style
// is the skyline; an empty list is the default.
func ParseLook(style, scenery, hud string) (Look, error) {
	l := DefaultLook()
	switch s := strings.ToLower(strings.TrimSpace(style)); s {
	case "":
	case StyleSkyline, StyleTreemap, StylePetri:
		l.Style = s
	default:
		return Look{}, fmt.Errorf("unknown style %q: use %s", style, strings.Join(Styles, ", "))
	}
	var err error
	if hud != "" {
		if l.HUD, err = scene.ParsePanels(hud); err != nil {
			return Look{}, err
		}
	}
	if scenery != "" {
		if l.IsMap() {
			l.MapScenery, err = territory.ParseScenery(l.shape(), scenery)
		} else {
			l.Scenery, err = skyline.ParseScenery(scenery)
		}
		if err != nil {
			return Look{}, fmt.Errorf("%s: %w", l.Style, err)
		}
	}
	return l, nil
}

// WithSummary is the look with the summary panel on.
func (l Look) WithSummary() Look {
	l.HUD |= scene.Summary
	return l
}

// Build makes the scene of a history in this look: frames frames at fps frames
// a second, with name in the header (not set when empty).
func (l Look) Build(h *history.History, name string, frames, fps int) scene.Scene {
	if l.IsMap() {
		m := territory.New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, frames), fps, l.shape())
		if name != "" {
			m.SetName(name)
		}
		m.SetScenery(l.MapScenery)
		m.SetHUD(l.HUD)
		return m
	}
	c := Build(h, name, frames, fps)
	c.SetScenery(l.Scenery)
	c.SetHUD(l.HUD)
	return c
}
