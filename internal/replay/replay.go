// Package replay holds what every way of showing a replay needs to agree on:
// how many frames a replay has, how the city is built from a history, and
// which picture belongs to which step. The terminal player, the files the terminal
// command saves and the web player all use it.
package replay

import (
	"math"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// The size used before SetSize is called.
const defaultW, defaultH = 120, 40

// FrameCount is the number of frames of a replay: duration times fps, at
// least one. It does not count the frames in which the last picture is held.
func FrameCount(duration float64, fps int) int {
	return max(1, int(math.RoundToEven(duration*float64(fps))))
}

// Build makes the city of a history: the plan from the whole history, the
// schedule that spreads the commits over the frames of the timing, and the
// name shown in the header (not set when name is empty).
func Build(h *history.History, name string, timing Timing, fps int) *skyline.City {
	c := skyline.New(plan.Build(h, 0), h, timing.Schedule(h.Commits), fps)
	if name != "" {
		c.SetName(name)
	}
	return c
}

// Replay is a replay that can be asked for the picture of any step. A scene
// moves forward only, so going back builds a new one and moves it up to the
// step asked for.
type Replay struct {
	h      *history.History
	name   string
	timing Timing
	frames int
	fps    int
	w, h2  int
	look   Look

	scene   scene.Scene
	applied int
}

// New prepares a replay with the frames and the pace of timing, at fps frames
// per second, in the default look.
func New(h *history.History, name string, timing Timing, fps int) *Replay {
	timing.Frames = max(1, timing.Frames)
	r := &Replay{h: h, name: name, timing: timing, frames: timing.Frames, fps: max(1, fps), w: defaultW, h2: defaultH, look: DefaultLook()}
	r.reset()
	return r
}

func (r *Replay) reset() {
	r.scene = r.look.Build(r.h, r.name, r.timing, r.fps)
	r.scene.SetSize(r.w, r.h2)
	r.applied = 0
}

// SetLook chooses the style and what is drawn. The replay starts again from
// the first frame; Steps may change, since the summary is held longer than
// the bare last picture.
func (r *Replay) SetLook(l Look) {
	r.look = l
	r.reset()
}

// SetTiming changes the number of frames and the pace. The replay starts
// again from the first frame; Steps changes with the frames. The history is not
// read again.
func (r *Replay) SetTiming(t Timing) {
	t.Frames = max(1, t.Frames)
	r.timing = t
	r.frames = t.Frames
	r.reset()
}

// Timing is the number of frames and the pace of the replay.
func (r *Replay) Timing() Timing { return r.timing }

// Look is the look of the replay.
func (r *Replay) Look() Look { return r.look }

// Frames is the number of frames of the replay.
func (r *Replay) Frames() int { return r.frames }

// Steps is the number of pictures: the frames, then the frames in which the
// last picture is held, with the summary on it.
func (r *Replay) Steps() int { return r.frames + r.scene.HoldFrames() }

// Scene is the scene, at the step last asked for.
func (r *Replay) Scene() scene.Scene { return r.scene }

// City is the city, at the step last asked for, or nil when the style is not
// the skyline.
func (r *Replay) City() *skyline.City {
	c, _ := r.scene.(*skyline.City)
	return c
}

// SetSize sets the size of the picture in cells. The scene adjusts to it and
// the replay goes on from where it is.
func (r *Replay) SetSize(w, h int) {
	w, h = max(w, 1), max(h, 1)
	if w == r.w && h == r.h2 {
		return
	}
	r.w, r.h2 = w, h
	r.scene.SetSize(w, h)
}

// Grid moves the scene to step (from 1 to Steps) and draws it. The scene is
// updated at every step on the way, drawn or not, so a jump gives the same
// picture as playing every frame. A step outside the range is moved into it.
func (r *Replay) Grid(step int) *cell.Grid {
	step = min(max(step, 1), r.Steps())
	if step < r.applied {
		r.reset()
	}
	for f := r.applied + 1; f <= step; f++ {
		r.scene.Update(f)
	}
	r.applied = step
	return r.scene.Render(step)
}

// shownCommit is the commit a scene shows in its header and ticker: the one
// it features, for a scene that holds a commit on show for a while so that it
// can be read (the skyline), else the last one applied.
func shownCommit(s scene.Scene) *history.Commit {
	if f, ok := s.(interface{ Featured() *history.Commit }); ok {
		return f.Featured()
	}
	return s.Current()
}

// StepAt is the first step whose picture shows a commit with an author date
// not before date (YYYY-MM-DD; a longer text is cut to that), so the date in
// the header is never before the one asked for. The commit shown is the one
// the style puts on show, which is not always the last one applied. The
// frames of the replay are searched first; when the commit on show does not
// reach the date in them, although the last one applied does (a date near the
// end), the frames that hold the last picture are searched, and when it does
// not reach it there either, the step is the first frame whose last commit
// applied has the date. It is false when no commit of the replay has a date
// not before date. The search starts from the first frame and leaves the
// scene at the step it ends on; Grid of the step found draws it as playing
// every frame does.
func (r *Replay) StepAt(date string) (int, bool) {
	if len(date) > 10 {
		date = date[:10]
	}
	if r.applied > 0 {
		r.reset()
	}
	reached := 0 // the first frame whose last commit applied has the date
	for f := 1; f <= r.frames; f++ {
		r.scene.Update(f)
		r.applied = f
		if cur := shownCommit(r.scene); cur != nil && cur.Date >= date {
			return f, true
		}
		if cur := r.scene.Current(); reached == 0 && cur != nil && cur.Date >= date {
			reached = f
		}
	}
	if reached == 0 {
		return 0, false
	}
	for f := r.frames + 1; f <= r.Steps(); f++ {
		r.scene.Update(f)
		r.applied = f
		if cur := shownCommit(r.scene); cur != nil && cur.Date >= date {
			return f, true
		}
	}
	return reached, true
}
