package replay

import (
	"errors"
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
	// Highlight is the name of the author drawn in their own colour, with
	// every other author in grey. Empty is no highlight. Check tells whether
	// the history has an author of that name; Build leaves the highlight off when not.
	Highlight string
}

// ErrUnknownAuthor is what Check returns when no author has the name.
var ErrUnknownAuthor = errors.New("no such author")

// UnknownAuthorError is the error of a highlight name that no author has. It
// matches ErrUnknownAuthor with errors.Is.
type UnknownAuthorError struct{ Name string }

func (e *UnknownAuthorError) Error() string        { return fmt.Sprintf("no author named %q", e.Name) }
func (e *UnknownAuthorError) Is(target error) bool { return target == ErrUnknownAuthor }

// findAuthors looks a name up among the authors of the commits, ignoring case
// and surrounding spaces, and gives every author that matches, as the history
// spells them, in the order they first appear. Names that differ only by case
// are different authors to the history and are all given.
func findAuthors(h *history.History, name string) []string {
	want := strings.TrimSpace(name)
	var found []string
	seen := map[string]bool{}
	for i := range h.Commits {
		a := h.Commits[i].Author
		if seen[a] {
			continue
		}
		seen[a] = true
		if strings.EqualFold(strings.TrimSpace(a), want) {
			found = append(found, a)
		}
	}
	return found
}

// Check tells whether the highlight of the look names an author of h. It is
// nil when there is no highlight. The history is the one the scene is built
// from, so it is already filtered.
func (l Look) Check(h *history.History) error {
	if l.Highlight == "" {
		return nil
	}
	if len(findAuthors(h, l.Highlight)) == 0 {
		return &UnknownAuthorError{Name: l.Highlight}
	}
	return nil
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

// Build makes the scene of a history in this look: the frames and the pace of
// timing, at fps frames a second, with name in the header (not set when empty). A highlight that no
// author has is left off: callers that must refuse it use Check first.
func (l Look) Build(h *history.History, name string, timing Timing, fps int) scene.Scene {
	if l.IsMap() {
		m := territory.New(plan.Build(h, 0), h, timing.Schedule(h.Commits), fps, l.shape())
		if name != "" {
			m.SetName(name)
		}
		m.SetScenery(l.MapScenery)
		m.SetHUD(l.HUD)
		m.SetHighlight(l.highlighted(h)...)
		return m
	}
	c := Build(h, name, timing, fps)
	c.SetScenery(l.Scenery)
	c.SetHUD(l.HUD)
	c.SetHighlight(l.highlighted(h)...)
	return c
}

// highlighted is every author to highlight, as the history spells them.
func (l Look) highlighted(h *history.History) []string {
	if l.Highlight == "" {
		return nil
	}
	return findAuthors(h, l.Highlight)
}
