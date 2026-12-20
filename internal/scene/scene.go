// Package scene defines what a scene is. A scene turns a history into
// something that can be shown, one frame at a time. The skyline (the city
// that grows) and the territory map are scenes.
package scene

import (
	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
)

// Scene is the animated part of the program.
//
// Update advances the state of the scene to the given frame (counted from 1).
// It always advances, whether or not the frame is later drawn, so that
// skipping a frame never changes the animation. Frames are given in
// increasing order.
//
// Render draws a frame and takes no part in changing state. Frames after the
// last frame of the replay show the last picture, held for HoldFrames frames.
//
// SetSize tells the scene the size of the screen in cells; the scene goes on
// from where it is.
//
// Current is the last commit applied, nil before the first one. Summary is
// the line that says what the replay showed, for a history called name.
type Scene interface {
	Update(frame int)
	Render(frame int) *cell.Grid
	SetSize(w, h int)
	HoldFrames() int
	Current() *history.Commit
	Summary(name string) string
}
