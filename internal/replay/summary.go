package replay

import "github.com/ctaverna/repolapse/internal/scene"

// Summary is the line that says what a replay showed: it is printed when the
// terminal replay ends, and read out by the web player.
func Summary(name string, s scene.Scene) string {
	return s.Summary(name)
}
