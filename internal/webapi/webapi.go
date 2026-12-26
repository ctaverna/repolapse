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
	"unicode/utf8"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/pathfilter"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene"
)

// Limits on what the page may ask for.
const (
	MaxFPS      = 60
	MaxDuration = 600.0
	MaxCols     = 400
	MaxRows     = 200

	// MaxPatterns is the most patterns a list of filters may have, and
	// MaxPatternLen and MaxNameLen the most characters of a pattern and of
	// the name to highlight. Over a limit the parameter is ignored.
	MaxPatterns   = 20
	MaxPatternLen = 100
	MaxNameLen    = 100

	DefaultFPS = 24
)

// The length and the pace of a link that has a start time `t` and does not
// say its own. They are the defaults of the links written before the
// automatic length and pace existed (60 seconds, and the only schedule there
// was), kept so that an old link shows the same moment at the same `t`. They
// are not the defaults of the program (replay.DefaultPacing) and do not change
// with it. A `duration` or a `pace` in the link always wins, each on its own.
const (
	LinkStartDuration             = 60.0
	LinkStartPace     replay.Pace = replay.PaceCommits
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
	// Seconds is the length of the replay, without the held last picture, and
	// Pace the pace in use (commits or time, never auto). AutoDuration and
	// AutoPace tell which of them was chosen by auto.
	Seconds                float64
	Pace                   string
	AutoDuration, AutoPace bool
	// Highlight is the name of the author highlighted: empty when none was
	// asked for or when it was ignored.
	Highlight string
	// Notices are short messages for the visitor, in plain text: a filter
	// or a highlight that could not be used, and so was left out. The
	// replay plays without the setting that failed and with the others.
	Notices []string
}

// Player holds a loaded replay.
type Player struct {
	r    *replay.Replay
	fps  int
	h    *history.History // the history on show: filtered, when a filter was given
	name string
	cols int
	rows int
}

// Options say how to play a history. A zero value is the default.
type Options struct {
	// Duration is the length of the replay in seconds, or AutoDuration to take
	// it from the history; FPS is the frames a second. Zero Duration without
	// AutoDuration is the default of the program, but for a link with a start
	// (HasStart), where it is LinkStartDuration.
	Duration     float64
	AutoDuration bool
	FPS          int
	// Pace is commits, time or auto, in any case. Empty is the default of
	// the program, but for a link with a start (HasStart), where it is
	// LinkStartPace.
	Pace string
	// HasStart tells that the link has a start time `t`.
	HasStart bool
	// Style is the way to show the history. Empty means "skyline".
	Style string
	// Scenery and HUD are lists as the command line takes them (see
	// skyline.ParseScenery and skyline.ParseHUD). Empty means the default.
	Scenery string
	HUD     string
	// Exclude and Only are the filters of --exclude and --only, applied once,
	// when the history is read. Highlight is the name of the author to draw
	// in colour, with the others in grey.
	Exclude, Only []string
	Highlight     string
}

// Load reads a history file (plain or gzip) and prepares a replay of
// duration seconds at fps frames per second. Zero means the default.
func Load(data []byte, duration float64, fps int) (p *Player, info Info, err error) {
	return LoadWith(data, Options{Duration: duration, FPS: fps})
}

// LoadWith is Load with all the options.
func LoadWith(data []byte, o Options) (p *Player, info Info, err error) {
	defer recoverTo(&err)
	fps := o.FPS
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
	pacing, err := checkPacing(o.Pace, o.Duration, o.AutoDuration)
	if err != nil {
		return nil, Info{}, err
	}
	if o.HasStart {
		if pacing.Duration == 0 && !pacing.AutoDuration {
			pacing.Duration = LinkStartDuration
		}
		if pacing.Pace == "" {
			pacing.Pace = LinkStartPace
		}
	}
	h, meta, err := histfile.Decode(bytes.NewReader(data), 0)
	if err != nil {
		return nil, Info{}, err
	}
	var notices []string
	h, notices = filtered(h, o.Only, o.Exclude)
	look.Highlight = o.Highlight
	if msg := checkHighlight(look, h); msg != "" {
		notices = append(notices, msg)
		look.Highlight = ""
	}
	res := pacing.Resolve(h, fps)
	r := replay.New(h, meta.Name, res.Timing, fps)
	r.SetLook(look)
	p = &Player{r: r, fps: fps, h: h, name: meta.Name, cols: 120, rows: 40}
	info = p.info(res)
	info.Name, info.URL, info.Anonymized = meta.Name, meta.URL, meta.Anonymized
	info.Notices = notices
	return p, info, nil
}

// checkPacing reads the pace and the length as the page gives them. A number
// of seconds must be above zero and at most MaxDuration; zero is the default
// of the caller. The one place that decides what is refused, for the load and
// for SetPacing.
func checkPacing(pace string, duration float64, auto bool) (replay.Pacing, error) {
	pc, err := replay.ParsePace(pace)
	if err != nil {
		return replay.Pacing{}, err
	}
	if !auto && (math.IsNaN(duration) || duration < 0 || duration > MaxDuration) {
		return replay.Pacing{}, fmt.Errorf("duration must be between 0 and %v seconds", MaxDuration)
	}
	if auto {
		duration = 0
	}
	return replay.Pacing{Pace: pc, Duration: duration, AutoDuration: auto}, nil
}

// info is what the page learns about the replay that is on show.
func (p *Player) info(res replay.Resolved) Info {
	look := p.r.Look()
	return Info{
		Style:   look.Style,
		Commits: len(p.h.Commits), Authors: len(p.h.Authors()), Files: len(p.h.Files()),
		Steps: p.r.Steps(), Frames: res.Frames, FPS: p.fps,
		Seconds: res.Seconds, Pace: string(res.Pace),
		AutoDuration: res.AutoDuration, AutoPace: res.AutoPace,
		Highlight: look.Highlight,
	}
}

// SetPacing changes the pace and the length of the replay on show, with the
// values Options takes (an empty pace and a zero length are the defaults of
// the program) and the limits the load applies. The history is not read again:
// the schedule is built again from the one that is kept. It refuses what
// LoadWith refuses, and then the replay is as it was. The replay starts again
// from the first frame; the page keeps its place as a share of the length.
func (p *Player) SetPacing(pace string, duration float64, auto bool) (info Info, err error) {
	defer recoverTo(&err)
	pacing, err := checkPacing(pace, duration, auto)
	if err != nil {
		return Info{}, err
	}
	res := pacing.Resolve(p.h, p.fps)
	p.r.SetTiming(res.Timing)
	info = p.info(res)
	info.Name = p.name
	return info, nil
}

// filtered applies the filters to the history. A list over a limit is
// ignored. A filter that fails (a bad pattern, no file left, no commit left)
// is ignored as a whole and the history is returned as it is; the second
// result says what was left out and why.
func filtered(h *history.History, only, exclude []string) (*history.History, []string) {
	var notices []string
	for _, l := range []struct {
		name string
		list *[]string
	}{{"only", &only}, {"exclude", &exclude}} {
		if len(*l.list) > MaxPatterns {
			notices = append(notices, fmt.Sprintf("The %s list was ignored: it has more than %d patterns.", l.name, MaxPatterns))
			*l.list = nil
			continue
		}
		for _, pat := range *l.list {
			if utf8.RuneCountInString(pat) > MaxPatternLen {
				notices = append(notices, fmt.Sprintf("The %s list was ignored: a pattern is longer than %d characters.", l.name, MaxPatternLen))
				*l.list = nil
				break
			}
		}
	}
	f, err := pathfilter.Compile(only, exclude)
	if err == nil && f != nil {
		var fh *history.History
		if fh, _, err = history.Filter(h, f.Selected); err == nil {
			return fh, notices
		}
	}
	if err != nil {
		notices = append(notices, "The filters were ignored: "+err.Error())
	}
	return h, notices
}

// checkHighlight is the message to show when the highlight of the look cannot
// be used on the history, or empty when it can.
func checkHighlight(look replay.Look, h *history.History) string {
	if utf8.RuneCountInString(look.Highlight) > MaxNameLen {
		return fmt.Sprintf("The highlight was ignored: the name is longer than %d characters.", MaxNameLen)
	}
	if err := look.Check(h); err != nil {
		return "The highlight was ignored: " + err.Error()
	}
	return ""
}

// Styles lists the styles the page may offer, the default first.
func Styles() []string { return append([]string(nil), replay.Styles...) }

// Style is the style on show.
func (p *Player) Style() string { return p.r.Look().Style }

// Configure changes the style and what is drawn, with lists as in Options;
// an empty style keeps the one on show. highlight is the name of the author
// to highlight, empty for none; it is looked up in the history on show, which
// is not read again. A name that no author has is not an error: the highlight
// is left off, the rest is applied, and notice says so. The replay goes on
// from where the page is; it returns the number of steps, which can change
// (the summary is held longer than the bare last picture). The scenery list
// is the one of the style asked for.
func (p *Player) Configure(style, scenery, hud, highlight string) (steps int, notice string, err error) {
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
		return 0, "", err
	}
	look.Highlight = highlight
	if notice = checkHighlight(look, p.h); notice != "" {
		look.Highlight = ""
	}
	p.r.SetLook(look)
	return p.r.Steps(), notice, nil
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
