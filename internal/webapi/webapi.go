// Package webapi is what the web player asks of the program: load a history
// file, set the size of the picture, and draw the picture of a step into
// buffers. It has no dependency on the browser, so it is tested on any
// machine; cmd/repolapse-web only connects it to JavaScript.
package webapi

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene"
)

// Limits on what the page may ask for.
const (
	MaxFPS      = 60
	MaxDuration = 600.0
	MaxCols     = 400
	MaxRows     = 200

	DefaultDuration = 60.0
	DefaultFPS      = 24
)

// The styles, as the address of the page names them.
const (
	// StyleSkyline is the city that grows.
	StyleSkyline = replay.StyleSkyline
	// StyleTreemap is the territory map with tiles packed in rectangles.
	StyleTreemap = replay.StyleTreemap
	// StylePetri is the territory map with colonies that grow in a dish.
	StylePetri = replay.StylePetri
)

// labels are what the page shows for each name of a list.
var labels = map[string]string{
	"trees": "Trees", "weather": "Weather", "traffic": "Traffic",
	"gaps": "Gaps (big tiles)", "flash": "Flash on change",
	"motion": "Motion", "life": "Life", "fade": "Grey with age",
	"header": "Header", "board": "Authors", "calendar": "Calendar", "ticker": "Ticker",
	"summary": "Summary at the end",
}

// Switch is one choice the page may offer the visitor: a part of the picture
// that can be on or off. Which switches there are depends on the style, so
// the page builds its panel from what Switches says.
type Switch struct {
	// Group is the name of the list the switch belongs to in the address
	// (for the skyline, "scenery" or "hud"), and ID its name in that list.
	Group, ID string
	// Label is what the page shows.
	Label string
	// Default tells whether it is on when the address says nothing.
	Default bool
}

// Switches lists the choices of a style. Empty means "skyline".
func Switches(style string) ([]Switch, error) {
	switch style {
	case "":
		style = StyleSkyline
	case StyleSkyline, StyleTreemap, StylePetri:
	default:
		return nil, fmt.Errorf("unknown style %q: use %s", style, strings.Join(replay.Styles, ", "))
	}
	// The scenery is each style's own, all on by default; the panels are the
	// same for every style, all on but the summary.
	var out []Switch
	for _, id := range replay.SceneryNames(style) {
		out = append(out, Switch{"scenery", id, labels[id], true})
	}
	for _, id := range scene.PanelNames {
		out = append(out, Switch{"hud", id, labels[id], id != "summary"})
	}
	return out, nil
}

// Info is what the page learns when a file is loaded.
type Info struct {
	// Style is the way the history is shown: skyline, treemap or petri.
	Style      string
	Name       string
	URL        string
	Commits    int
	Authors    int
	Files      int
	Anonymized bool
	Steps      int
	Frames     int
	FPS        int
}

// Player holds a loaded replay.
type Player struct {
	r    *replay.Replay
	name string
	cols int
	rows int
}

// Options say how to play a history. A zero value is the default.
type Options struct {
	// Duration is the length of the replay in seconds, FPS the frames a second.
	Duration float64
	FPS      int
	// Style is the way to show the history. Empty means "skyline".
	Style string
	// Scenery and HUD are lists as the command line takes them (see
	// skyline.ParseScenery and skyline.ParseHUD). Empty means the default.
	Scenery string
	HUD     string
}

// Load reads a history file (plain or gzip) and prepares a replay of
// duration seconds at fps frames per second. Zero means the default.
func Load(data []byte, duration float64, fps int) (p *Player, info Info, err error) {
	return LoadWith(data, Options{Duration: duration, FPS: fps})
}

// LoadWith is Load with all the options.
func LoadWith(data []byte, o Options) (p *Player, info Info, err error) {
	defer recoverTo(&err)
	duration, fps := o.Duration, o.FPS
	if duration == 0 {
		duration = DefaultDuration
	}
	if fps == 0 {
		fps = DefaultFPS
	}
	look, err := replay.ParseLook(o.Style, o.Scenery, o.HUD)
	if err != nil {
		return nil, Info{}, err
	}
	if fps < 1 || fps > MaxFPS {
		return nil, Info{}, fmt.Errorf("fps must be between 1 and %d", MaxFPS)
	}
	if math.IsNaN(duration) || !(duration > 0) || duration > MaxDuration {
		return nil, Info{}, fmt.Errorf("duration must be between 0 and %v seconds", MaxDuration)
	}
	h, meta, err := histfile.Decode(bytes.NewReader(data), 0)
	if err != nil {
		return nil, Info{}, err
	}
	frames := replay.FrameCount(duration, fps)
	r := replay.New(h, meta.Name, frames, fps)
	r.SetLook(look)
	p = &Player{r: r, name: meta.Name, cols: 120, rows: 40}
	info = Info{
		Style: look.Style, Name: meta.Name, URL: meta.URL, Anonymized: meta.Anonymized,
		Commits: len(h.Commits), Authors: len(h.Authors()), Files: len(h.Files()),
		Steps: r.Steps(), Frames: frames, FPS: fps,
	}
	return p, info, nil
}

// Styles lists the styles the page may offer, the default first.
func Styles() []string { return append([]string(nil), replay.Styles...) }

// Style is the style on show.
func (p *Player) Style() string { return p.r.Look().Style }

// Configure changes the style and what is drawn, with lists as in Options;
// an empty style keeps the one on show. The replay goes on from where the
// page is; it returns the number of steps, which can change (the summary is
// held longer than the bare last picture). The scenery list is the one of the
// style asked for.
func (p *Player) Configure(style, scenery, hud string) (steps int, err error) {
	defer recoverTo(&err)
	if style == "" {
		style = p.r.Look().Style
	}
	// An empty list is none, as the page sends it when every switch is off.
	if scenery == "" {
		scenery = "none"
	}
	if hud == "" {
		hud = "none"
	}
	look, err := replay.ParseLook(style, scenery, hud)
	if err != nil {
		return 0, err
	}
	p.r.SetLook(look)
	return p.r.Steps(), nil
}

// SetSize sets the size of the picture in cells.
func (p *Player) SetSize(cols, rows int) (err error) {
	defer recoverTo(&err)
	if cols < 1 || rows < 1 || cols > MaxCols || rows > MaxRows {
		return fmt.Errorf("the size must be between 1x1 and %dx%d", MaxCols, MaxRows)
	}
	p.cols, p.rows = cols, rows
	p.r.SetSize(cols, rows)
	return nil
}

// CellBytes is the length of the buffers Render needs for the current size:
// runes takes 4 bytes a cell, fg and bg 3 bytes a cell.
func (p *Player) CellBytes() (runes, colour int) {
	n := p.cols * p.rows
	return 4 * n, 3 * n
}

// Render draws a step (from 1) and writes it into the buffers: the rune of
// each cell as a little-endian 32-bit number (0 for the second half of a wide
// character), then the foreground and background colours as three bytes. It
// returns the size of the picture.
func (p *Player) Render(step int, runes, fg, bg []byte) (cols, rows int, err error) {
	defer recoverTo(&err)
	wantR, wantC := p.CellBytes()
	if len(runes) < wantR || len(fg) < wantC || len(bg) < wantC {
		return 0, 0, fmt.Errorf("the buffers are too small for %dx%d cells", p.cols, p.rows)
	}
	g := p.r.Grid(step)
	if g.W != p.cols || g.H != p.rows {
		return 0, 0, errors.New("the picture does not have the size asked for")
	}
	for i, c := range g.Cells {
		r := uint32(c.Rune)
		runes[4*i], runes[4*i+1], runes[4*i+2], runes[4*i+3] = byte(r), byte(r>>8), byte(r>>16), byte(r>>24)
		fg[3*i], fg[3*i+1], fg[3*i+2] = c.FG.R, c.FG.G, c.FG.B
		bg[3*i], bg[3*i+1], bg[3*i+2] = c.BG.R, c.BG.G, c.BG.B
	}
	return g.W, g.H, nil
}

// Summary says what the replay showed, for the text alternative of the page.
// It is meant for the last step.
func (p *Player) Summary() string {
	return replay.Summary(p.name, p.r.Scene())
}

// recoverTo turns a panic into an error: a history the program cannot handle
// must show a message in the page, not stop the module.
func recoverTo(err *error) {
	if v := recover(); v != nil {
		*err = fmt.Errorf("internal error: %v", v)
	}
}
