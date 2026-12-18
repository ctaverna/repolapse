package skyline

import (
	"fmt"
	"strings"
)

// Scenery says which of the extras of the picture are drawn. The towers, the
// street and the sky are always there.
type Scenery uint8

const (
	// Trees: the avenue of trees between the towers and the street.
	Trees Scenery = 1 << iota
	// Weather: what falls through the sky in spring, autumn and winter.
	Weather
	// Traffic: the vehicles on the street.
	Traffic
	// AllScenery is everything; it is the default.
	AllScenery = Trees | Weather | Traffic
)

// Has tells whether all of the parts in s are on.
func (s Scenery) Has(parts Scenery) bool { return s&parts == parts }

// ParseScenery reads a list such as "trees,traffic", or "all", or "none".
func ParseScenery(list string) (Scenery, error) {
	var s Scenery
	for _, name := range strings.Split(list, ",") {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "all":
			s |= AllScenery
		case "none", "":
		case "trees":
			s |= Trees
		case "weather":
			s |= Weather
		case "traffic":
			s |= Traffic
		default:
			return 0, fmt.Errorf("unknown scenery %q: use all, none, trees, weather or traffic", name)
		}
	}
	return s, nil
}

// SetScenery chooses what is drawn besides the towers. Without trees the
// towers stand on the street, with more room to grow.
func (c *City) SetScenery(s Scenery) {
	c.scenes = s
	c.SetLayout(c.rawLayout)
}
