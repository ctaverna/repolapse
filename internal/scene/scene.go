// Package scene defines what a scene is. A scene turns a history into
// something that can be shown, one frame at a time. The skyline is the first
// scene.
package scene

// Scene is the animated part of the program.
//
// Update advances the state of the scene to the given frame (counted from 1).
// It always advances, whether or not the frame is later drawn, so that
// skipping a frame never changes the animation. Frames are given in
// increasing order.
//
// Rendering and plain output are added to this interface by the tasks that
// implement them; Render will take no part in changing state.
type Scene interface {
	Update(frame int)
}
