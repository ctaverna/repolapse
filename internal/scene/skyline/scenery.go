package skyline

import "github.com/ctaverna/repolapse/internal/scene"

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

// SceneryNames are the names of the extras, in the order of their bits.
var SceneryNames = []string{"trees", "weather", "traffic"}

// ParseScenery reads a list such as "trees,traffic", or "all", or "none".
func ParseScenery(list string) (Scenery, error) {
	bits, err := scene.ParseList(list, "scenery", SceneryNames)
	return Scenery(bits), err
}

// SetScenery chooses what is drawn besides the towers. Without trees the
// towers stand on the street, with more room to grow.
func (c *City) SetScenery(s Scenery) {
	c.scenes = s
	c.SetLayout(c.rawLayout)
}
