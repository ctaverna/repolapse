package player

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

const (
	fps    = 12
	frames = 24
	period = time.Second / fps
)

// testCity is a city of 400 commits in about 20 directories.
func testCity(t testing.TB) *skyline.City {
	t.Helper()
	h := &history.History{}
	authors := []string{"Ada Lovelace", "Grace Hopper", "Linus T"}
	start := time.Date(2010, 3, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 400; i++ {
		d := start.AddDate(0, 0, i/6)
		h.Commits = append(h.Commits, history.Commit{
			Hash: fmt.Sprintf("%040x", i+1), Short: fmt.Sprintf("%07x", i+1),
			Author: authors[i%3], Date: d.Format("2006-01-02"), Hour: float64(i%24) + 0.5, TZ: "Z",
			CTime: d.Unix() + int64(i%6)*3600, Subject: fmt.Sprintf("change %d", i),
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("dir%02d/sub%d/f%d.go", i%20, i%3, i)}},
		})
	}
	c := skyline.New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, frames), fps)
	c.SetName("acme")
	return c
}

// clock is a clock that moves only when told to.
type clock struct{ t time.Time }

func newClock() *clock { return &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }

func (c *clock) Now() time.Time        { return c.t }
func (c *clock) Sleep(d time.Duration) { c.t = c.t.Add(d) }

// recorder is a terminal: it keeps what is written, and can be told that each
// write takes time, or that it fails.
type recorder struct {
	sb      strings.Builder
	clk     *clock
	cost    time.Duration
	failAt  int // fail the n-th write, from 1; 0 for never
	writes  int
	failErr error
}

func (r *recorder) Write(p []byte) (int, error) {
	r.writes++
	if r.failAt > 0 && r.writes == r.failAt {
		if r.failErr == nil {
			r.failErr = errors.New("disk full")
		}
		return 0, r.failErr
	}
	if r.clk != nil {
		r.clk.t = r.clk.t.Add(r.cost)
	}
	return r.sb.Write(p)
}

func (r *recorder) String() string { return r.sb.String() }

func fixedSize(w, h int) func() (int, int) { return func() (int, int) { return w, h } }

// options is a replay of the test city, with a fake clock and terminal.
func options(t testing.TB) (Options, *clock, *recorder) {
	t.Helper()
	clk := newClock()
	rec := &recorder{clk: clk}
	return Options{
		Scene: testCity(t), Frames: frames, FPS: fps, Mode: term.None,
		Out: rec, Size: fixedSize(120, 40), Now: clk.Now, Sleep: clk.Sleep,
	}, clk, rec
}

// pictures cuts what was written into the pictures, leaving out the control
// sequences around them.
func pictures(out string) []string {
	out = strings.TrimPrefix(out, enterSeq)
	out = strings.TrimSuffix(out, restoreSeq)
	out = strings.ReplaceAll(out, clearSeq, "")
	parts := strings.Split(out, homeSeq)
	return parts[1:]
}

func TestPlayKeepsTheTime(t *testing.T) {
	o, clk, rec := options(t)
	start := clk.t
	res, err := Play(context.Background(), o)
	if err != nil || res != Finished {
		t.Fatalf("result %v, error %v", res, err)
	}
	hold := o.Scene.HoldFrames()
	if want := time.Duration(frames+hold) * period; clk.t.Sub(start) != want {
		t.Errorf("the replay took %v, want %v", clk.t.Sub(start), want)
	}
	if got := len(pictures(rec.String())); got != frames+hold {
		t.Errorf("%d pictures, want %d (every frame, none late)", got, frames+hold)
	}
}

func TestPlayEntersAndRestores(t *testing.T) {
	o, _, rec := options(t)
	if _, err := Play(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	out := rec.String()
	if !strings.HasPrefix(out, enterSeq) || !strings.HasSuffix(out, restoreSeq) {
		t.Errorf("the output does not start with the enter sequence and end with the restore one")
	}
	if strings.Count(out, restoreSeq) != 1 || strings.Count(out, "\x1b[?1049h") != 1 {
		t.Errorf("the terminal was entered or restored more than once")
	}
	// The restore undoes the enter, in the opposite order.
	for _, pair := range [][2]string{{"\x1b[?1049h", "\x1b[?1049l"}, {"\x1b[?25l", "\x1b[?25h"}, {"\x1b[?7l", "\x1b[?7h"}} {
		if !strings.Contains(enterSeq, pair[0]) || !strings.Contains(restoreSeq, pair[1]) {
			t.Errorf("%q is not undone by %q", pair[0], pair[1])
		}
	}
}

func TestLastPicturesHoldTheSummary(t *testing.T) {
	o, _, rec := options(t)
	o.Scene.(*skyline.City).SetHUD(skyline.AllHUD)
	if _, err := Play(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	pics := pictures(rec.String())
	hold := o.Scene.HoldFrames()
	for i, p := range pics {
		has := strings.Contains(p, "commits by")
		switch {
		case i < frames && has:
			t.Fatalf("picture %d, in the replay, already has the summary", i+1)
		case i >= frames && !has:
			t.Fatalf("picture %d, held, has no summary", i+1)
		}
	}
	if len(pics) != frames+hold {
		t.Fatalf("%d pictures", len(pics))
	}
}

func TestLateFramesAreSkippedButTheStateIsNot(t *testing.T) {
	// A terminal on which every write takes three periods.
	slow, _, rec := options(t)
	rec.cost = 3 * period
	if _, err := Play(context.Background(), slow); err != nil {
		t.Fatal(err)
	}
	slowPics := pictures(rec.String())

	fast, _, fastRec := options(t)
	if _, err := Play(context.Background(), fast); err != nil {
		t.Fatal(err)
	}
	fastPics := pictures(fastRec.String())

	hold := slow.Scene.HoldFrames()
	if len(slowPics) >= len(fastPics) {
		t.Fatalf("a slow terminal drew %d pictures, a fast one %d", len(slowPics), len(fastPics))
	}
	if len(slowPics) < hold+1 {
		t.Errorf("the last frame and the %d held frames must all be drawn, got %d pictures", hold, len(slowPics))
	}
	// Skipping never changes what comes later: the last picture is the same.
	if slowPics[len(slowPics)-1] != fastPics[len(fastPics)-1] {
		t.Errorf("the last picture of a slow run differs from that of a fast one")
	}
}

func TestTheTerminalIsRestoredWhateverHappens(t *testing.T) {
	endsRestored := func(t *testing.T, rec *recorder) {
		t.Helper()
		if !strings.HasSuffix(rec.String(), restoreSeq) {
			t.Errorf("the output does not end with the restore sequence: %q", tail(rec.String()))
		}
		if strings.Count(rec.String(), restoreSeq) != 1 {
			t.Errorf("the terminal was restored %d times", strings.Count(rec.String(), restoreSeq))
		}
	}

	t.Run("quit key", func(t *testing.T) {
		for _, k := range []byte{'q', 'Q'} {
			o, _, rec := options(t)
			keys := make(chan byte, 1)
			keys <- k
			o.Keys = keys
			res, err := Play(context.Background(), o)
			if err != nil || res != Quit {
				t.Errorf("key %q: result %v, error %v", k, res, err)
			}
			endsRestored(t, rec)
		}
	})
	t.Run("ctrl-c", func(t *testing.T) {
		o, _, rec := options(t)
		keys := make(chan byte, 1)
		keys <- keyCtrlC
		o.Keys = keys
		res, err := Play(context.Background(), o)
		if err != nil || res != Interrupted {
			t.Errorf("result %v, error %v", res, err)
		}
		endsRestored(t, rec)
	})
	t.Run("context cancelled", func(t *testing.T) {
		o, _, rec := options(t)
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		o.Size = func() (int, int) {
			calls++
			if calls == 6 {
				cancel()
			}
			return 120, 40
		}
		res, err := Play(ctx, o)
		if err != nil || res != Interrupted {
			t.Errorf("result %v, error %v", res, err)
		}
		endsRestored(t, rec)
		if got := len(pictures(rec.String())); got < 3 || got > 6 {
			t.Errorf("%d pictures before the signal", got)
		}
	})
	t.Run("write error", func(t *testing.T) {
		o, _, rec := options(t)
		rec.failAt = 5
		_, err := Play(context.Background(), o)
		if err == nil || !strings.Contains(err.Error(), "disk full") {
			t.Errorf("error %v", err)
		}
		// The restore is written after the failed write, and may itself work.
		endsRestored(t, rec)
	})
	t.Run("panic", func(t *testing.T) {
		o, _, rec := options(t)
		calls := 0
		o.Size = func() (int, int) {
			calls++
			if calls == 7 {
				panic("boom")
			}
			return 120, 40
		}
		var got any
		func() {
			defer func() { got = recover() }()
			_, _ = Play(context.Background(), o)
		}()
		if got != "boom" {
			t.Errorf("the panic was %v, want it to go on", got)
		}
		endsRestored(t, rec)
	})
}

func tail(s string) string { return s[max(0, len(s)-40):] }

func TestPrepareAndItsUndo(t *testing.T) {
	o, _, rec := options(t)
	events := []string{}
	o.Prepare = func() (func(), error) {
		events = append(events, "prepare")
		return func() { events = append(events, "undo:"+fmt.Sprint(strings.HasSuffix(rec.String(), restoreSeq))) }, nil
	}
	if _, err := Play(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	// Undone once, after the restore sequence is written.
	if fmt.Sprint(events) != "[prepare undo:true]" {
		t.Errorf("events %v", events)
	}

	o2, _, rec2 := options(t)
	o2.Prepare = func() (func(), error) { return nil, errors.New("no raw mode") }
	_, err := Play(context.Background(), o2)
	if err == nil || rec2.String() != "" {
		t.Errorf("a failed Prepare should return its error and write nothing: %v, %q", err, rec2.String())
	}
}

func TestKeys(t *testing.T) {
	// Other keys do nothing.
	o, _, rec := options(t)
	keys := make(chan byte, 32)
	for _, k := range []byte("xyz \n\x04\x1b[A\x1bOB") {
		keys <- k
	}
	o.Keys = keys
	res, err := Play(context.Background(), o)
	if err != nil || res != Finished {
		t.Errorf("result %v, error %v", res, err)
	}
	if got := len(pictures(rec.String())); got != frames+o.Scene.HoldFrames() {
		t.Errorf("%d pictures: other keys changed the replay", got)
	}

	// A closed channel (the keyboard went away) does not stop the replay.
	o2, _, _ := options(t)
	closed := make(chan byte)
	close(closed)
	o2.Keys = closed
	if res, err := Play(context.Background(), o2); err != nil || res != Finished {
		t.Errorf("closed keys: result %v, error %v", res, err)
	}

	// No keyboard at all.
	o3, _, _ := options(t)
	o3.Keys = nil
	if res, err := Play(context.Background(), o3); err != nil || res != Finished {
		t.Errorf("no keys: result %v, error %v", res, err)
	}
}

func TestResize(t *testing.T) {
	o, _, rec := options(t)
	// The size at each frame; the first call is for the layout at the start.
	sizes := map[int][2]int{
		1: {120, 40}, 5: {80, 24}, 9: {20, 5}, 12: {1, 1}, 15: {120, 40}, 20: {200, 60},
	}
	cur := [2]int{120, 40}
	var seq [][2]int
	call := 0
	o.Size = func() (int, int) {
		call++
		if s, ok := sizes[call]; ok {
			cur = s
		}
		if call > 1 {
			seq = append(seq, cur) // one per frame
		}
		return cur[0], cur[1]
	}
	if _, err := Play(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	out := rec.String()
	// Five changes of size make five clears (the first picture is at the
	// size of the start).
	if got := strings.Count(out, clearSeq); got != 5 {
		t.Errorf("%d clears, want 5", got)
	}
	pics := pictures(out)
	if len(pics) != len(seq) {
		t.Fatalf("%d pictures for %d frames", len(pics), len(seq))
	}
	for i, p := range pics {
		if rows := strings.Count(p, "\r\n") + 1; rows != seq[i][1] {
			t.Fatalf("picture %d has %d rows on a screen of %d", i+1, rows, seq[i][1])
		}
	}
}

func TestColourModes(t *testing.T) {
	for _, c := range []struct {
		mode term.ColorMode
		want string
	}{
		{term.TrueColor, "38;2;"}, {term.ANSI256, "38;5;"}, {term.ANSI16, "\x1b[0;3"},
	} {
		o, _, rec := options(t)
		o.Mode = c.mode
		if _, err := Play(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rec.String(), c.want) {
			t.Errorf("%v: no %q in the output", c.mode, c.want)
		}
	}
	o, _, rec := options(t)
	o.Mode = term.None
	if _, err := Play(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	// With no colour, the only sequences are the ones that move the terminal.
	out := strings.NewReplacer(enterSeq, "", restoreSeq, "", homeSeq, "", clearSeq, "").Replace(rec.String())
	if strings.Contains(out, "\x1b") {
		t.Errorf("an escape sequence is left in a colourless run")
	}
}

func TestBadOptions(t *testing.T) {
	good, _, _ := options(t)
	for name, mutate := range map[string]func(*Options){
		"no scene":  func(o *Options) { o.Scene = nil },
		"no frames": func(o *Options) { o.Frames = 0 },
		"no fps":    func(o *Options) { o.FPS = 0 },
		"no output": func(o *Options) { o.Out = nil },
		"no size":   func(o *Options) { o.Size = nil },
	} {
		o := good
		mutate(&o)
		if _, err := Play(context.Background(), o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestRealClockAndKeys(t *testing.T) {
	// With the real clock, a key stops the wait between frames at once.
	o, _, rec := options(t)
	o.Now, o.Sleep = nil, nil
	o.Frames = 100000
	keys := make(chan byte, 1)
	o.Keys = keys
	go func() {
		time.Sleep(60 * time.Millisecond)
		keys <- 'q'
	}()
	start := time.Now()
	res, err := Play(context.Background(), o)
	if err != nil || res != Quit {
		t.Fatalf("result %v, error %v", res, err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the key took %v to be seen", took)
	}
	if !strings.HasSuffix(rec.String(), restoreSeq) {
		t.Errorf("not restored")
	}
}

func TestResultNames(t *testing.T) {
	if Finished.String() != "finished" || Quit.String() != "quit" || Interrupted.String() != "interrupted" {
		t.Errorf("names: %v %v %v", Finished, Quit, Interrupted)
	}
}
