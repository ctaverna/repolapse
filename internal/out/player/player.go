// Package player plays a replay in the terminal: it keeps time, draws the
// frames of a city on the alternate screen, skips drawing when late, holds the
// last picture with its summary, and puts the terminal back whatever happens.
package player

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// Control sequences. Entering turns on the alternate screen, hides the
// cursor, turns off line wrapping and clears the screen; restoring undoes
// them, in the opposite order.
const (
	enterSeq   = "\x1b[?1049h\x1b[?25l\x1b[?7l\x1b[2J"
	restoreSeq = "\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l"
	homeSeq    = "\x1b[H"
	clearSeq   = "\x1b[0m\x1b[2J"
)

// lateLimit: a frame more than this many periods late is not drawn.
const lateLimit = 2

// keyCtrlC is Ctrl+C, which arrives as a byte because raw mode turns off the
// terminal's own handling of it. Esc is not a key here: arrow keys and
// others begin with it, and must not end the replay.
const keyCtrlC = 0x03

// Result says how a replay ended.
type Result uint8

const (
	// Finished: the replay ran to its end and the last picture was held.
	Finished Result = iota
	// Quit: the user pressed q or Q.
	Quit
	// Interrupted: Ctrl+C, or a signal, or the context was cancelled.
	Interrupted
)

func (r Result) String() string {
	switch r {
	case Quit:
		return "quit"
	case Interrupted:
		return "interrupted"
	}
	return "finished"
}

// Options is everything Play needs.
type Options struct {
	// City is a new city, with its plan and schedule. Play updates it.
	City *skyline.City
	// Frames is the number of frames of the replay, not counting the frames in
	// which the last picture is held. FPS is how many are shown in a second.
	Frames, FPS int
	// Mode is the colour mode of the terminal.
	Mode term.ColorMode
	// Out is where the pictures go.
	Out io.Writer
	// Size gives the size of the terminal; it is called at every frame.
	Size func() (w, h int)
	// Keys gives the keys the user presses, one byte at a time. It may be nil.
	Keys <-chan byte
	// Prepare turns on what the terminal needs besides the sequences (raw
	// mode, virtual terminal processing) and returns a function that turns it
	// off. It may be nil.
	Prepare func() (restore func(), err error)
	// Now and Sleep stand for the clock; they default to the real one. When
	// Sleep is set, keys and the context are looked at between frames only.
	Now   func() time.Time
	Sleep func(time.Duration)
}

// Play plays the replay. It returns when the replay ends, when the user quits,
// when ctx is cancelled, or when a write fails. The terminal is put back in
// every case, including a panic, which then goes on.
func Play(ctx context.Context, o Options) (Result, error) {
	if o.City == nil || o.Frames < 1 || o.FPS < 1 || o.Out == nil || o.Size == nil {
		return Finished, errors.New("player: a city, frames, fps, an output and a size are needed")
	}
	if o.Now == nil {
		o.Now = time.Now
	}

	var undo func()
	if o.Prepare != nil {
		var err error
		if undo, err = o.Prepare(); err != nil {
			return Finished, err
		}
	}
	var once sync.Once
	restore := func() {
		once.Do(func() {
			_, _ = io.WriteString(o.Out, restoreSeq)
			if undo != nil {
				undo()
			}
		})
	}
	defer restore()

	if _, err := io.WriteString(o.Out, enterSeq); err != nil {
		return Finished, err
	}
	p := &state{o: o, keys: o.Keys}
	return p.run(ctx)
}

type state struct {
	o    Options
	keys <-chan byte
}

func (p *state) size() (int, int) {
	w, h := p.o.Size()
	return max(w, 1), max(h, 1)
}

func (p *state) run(ctx context.Context) (Result, error) {
	o := p.o
	w, h := p.size()
	o.City.SetLayout(skyline.NewLayout(w, h))

	period := time.Second / time.Duration(o.FPS)
	total := o.Frames + o.City.HoldFrames()
	start := o.Now()

	for f := 1; f <= total; f++ {
		if r, stop := p.poll(ctx); stop {
			return r, nil
		}
		if nw, nh := p.size(); nw != w || nh != h {
			w, h = nw, nh
			o.City.SetLayout(skyline.NewLayout(w, h))
			if _, err := io.WriteString(o.Out, clearSeq); err != nil {
				return Finished, err
			}
		}

		// The city moves at every frame, drawn or not.
		o.City.Update(f)

		late := o.Now().Sub(start) - time.Duration(f-1)*period
		if late < lateLimit*period || f >= o.Frames {
			if _, err := io.WriteString(o.Out, homeSeq+term.Encode(o.City.Render(f), o.Mode)); err != nil {
				return Finished, err
			}
		}

		if r, stop := p.wait(ctx, start.Add(time.Duration(f)*period)); stop {
			return r, nil
		}
	}
	return Finished, nil
}

// key says what a key means: whether to stop, and how.
func key(b byte) (Result, bool) {
	switch b {
	case 'q', 'Q':
		return Quit, true
	case keyCtrlC:
		return Interrupted, true
	}
	return Finished, false
}

// poll looks at the context and at the keys pressed so far, without waiting.
func (p *state) poll(ctx context.Context) (Result, bool) {
	if ctx.Err() != nil {
		return Interrupted, true
	}
	for {
		select {
		case b, ok := <-p.keys:
			if !ok {
				p.keys = nil
				return Finished, false
			}
			if r, stop := key(b); stop {
				return r, true
			}
		default:
			return Finished, false
		}
	}
}

// wait waits until a moment, and returns early when the user quits or the
// context is cancelled.
func (p *state) wait(ctx context.Context, until time.Time) (Result, bool) {
	d := until.Sub(p.o.Now())
	if d <= 0 {
		return Finished, false
	}
	if p.o.Sleep != nil {
		p.o.Sleep(d)
		return Finished, false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			return Finished, false
		case <-ctx.Done():
			return Interrupted, true
		case b, ok := <-p.keys:
			if !ok {
				p.keys = nil
				continue
			}
			if r, stop := key(b); stop {
				return r, true
			}
		}
	}
}
