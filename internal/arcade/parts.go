package arcade

import "github.com/ctaverna/repolapse/internal/scene"

// The parts of the picture that can be turned off in the page, by the names that --hud and --scenery take.
// header and ticker are the panels of the terminal that have the same names.
var (
	// PanelNames are the panels of the picture. names, words, legend and map are new; map is only in the authors view.
	PanelNames = []string{"header", "names", "words", "legend", "ticker", "map"}
	// SceneryNames are what is drawn besides the data.
	SceneryNames = []string{"lights", "particles"}
)

// ParseParts reads --hud and --scenery with the parser of the replay (scene.ParseList): a list of names, or
// all, or none, in any case. It gives the names that are off, in the order of PanelNames and then
// SceneryNames. An unknown name is an error that lists the valid ones.
func ParseParts(hud, scenery string) ([]string, error) {
	hidden := []string{}
	for _, c := range []struct {
		list, what string
		names      []string
	}{{hud, "panel", PanelNames}, {scenery, "scenery", SceneryNames}} {
		on, err := scene.ParseList(c.list, c.what, c.names)
		if err != nil {
			return nil, err
		}
		for i, n := range c.names {
			if on&(1<<i) == 0 {
				hidden = append(hidden, n)
			}
		}
	}
	return hidden, nil
}
