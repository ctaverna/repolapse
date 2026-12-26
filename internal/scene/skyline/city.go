package skyline

import (
	"hash/crc32"
	"math"
	"sort"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// State is the life of a building.
type State uint8

const (
	// Empty: no files, nothing to see.
	Empty State = iota
	// Build: the first file arrived; the building is under construction.
	Build
	// Up: the building stands.
	Up
	// Demo: the last file left; the building is coming down.
	Demo
)

func (s State) String() string {
	switch s {
	case Build:
		return "build"
	case Up:
		return "up"
	case Demo:
		return "demo"
	default:
		return "empty"
	}
}

const (
	buildSeconds = 1.6 // how long a construction lasts
	demoSeconds  = 1.2 // how long a demolition lasts
	fadeSeconds  = 1.6 // how long a lit window takes to fade
	// minFadeFrames keeps a window visible for a few frames even at a low
	// frame rate.
	minFadeFrames = 3

	// hysteresis: a group building changes its name only when another member
	// holds more than 25% plus 2 files above the current one.
	hysteresisFactor = 1.25
	hysteresisSlack  = 2

	// eventsKept: when the event log grows past this, only the newest
	// eventsTrim entries stay. The caption only looks back a few seconds.
	eventsKept = 200
	eventsTrim = 100
)

// Building is one tower of the city.
type Building struct {
	ID       int
	Name     string // the static name from the plan; the plain output uses it
	Label    string // the static label
	District string

	// Files is the number of live files in the building.
	Files int
	State State
	// Since is the frame at which the building entered its current state.
	Since int
	// Ever is true once the building has had a file.
	Ever bool
	// Display is the name to show now: for a building that groups sibling
	// directories, its largest member at this moment, with "+" when it has
	// company; otherwise the static label.
	Display string

	members map[string]int
	lead    string
	hasLead bool

	prevFiles int // Files at the end of the previous frame

	// What follows is animation state, advanced by Update and only read by
	// drawing.

	// Style is a stable number taken from the name, which picks the look
	// (roof, window pattern, width, tone).
	Style uint32
	// Shown is the animated height, in floors at the current scale. It eases
	// toward files / scale and is not a whole number.
	Shown float64
	// X is the animated left edge, in columns; HasX is false until the
	// building is first placed.
	X    float64
	HasX bool
	// Width is the width of the tower in columns.
	Width int
	// Crane says whether a construction site has a crane.
	Crane CraneState
	// Lit holds the windows lit by recent commits, by a key that is stable
	// for a file path; drawing turns a key into a window.
	Lit map[uint32]Window
	// Touch is the colour of the latest author to touch the building, and
	// TouchFrame the frame of that commit.
	Touch      cell.RGB
	TouchFrame int
}

// CraneState tells whether a construction site has a crane.
type CraneState uint8

const (
	// CraneUnset: not decided yet.
	CraneUnset CraneState = iota
	// CraneYes: the site has a crane.
	CraneYes
	// CraneNo: it has a hoist on the side of the scaffold instead.
	CraneNo
)

// WindowKind is what happened to the file behind a lit window.
type WindowKind uint8

const (
	// FileModified: an existing file changed.
	FileModified WindowKind = iota
	// FileAdded: a new file.
	FileAdded
	// FileDeleted: a file removed.
	FileDeleted
)

// Window is a window lit by a commit.
type Window struct {
	Frame int
	Color cell.RGB
	Kind  WindowKind
	// Grey is set when the author is drawn in grey by a highlight: the flash
	// of a new file is then kept low.
	Grey bool
}

// EventKind tells whether a building went up or came down.
type EventKind uint8

const (
	// GoingUp: a building started construction.
	GoingUp EventKind = iota
	// ComingDown: a building started demolition.
	ComingDown
)

// Event is a building going up or coming down.
type Event struct {
	Frame    int
	Kind     EventKind
	Building int
}

// City is the state of the skyline scene.
type City struct {
	plan      *plan.Plan
	commits   []history.Commit
	schedule  []int
	buildings []*Building

	files   map[string]struct{}
	applied int
	counts  map[string]int
	events  []Event

	fps         int
	buildFrames int
	demoFrames  int
	fadeFrames  int

	// The camera (see camera.go).
	maxFloors int
	scale     int // hundredths of a file per floor
	target    int
	zoomFrom  int // scale at the start of the latest pull-back; 0 for none
	zoomEnd   int // last frame in which the scale moved
	zoomStart int // frame in which the latest pull-back began
	started   bool
	lastScale int // the scale at the end of the previous frame

	// Placement (see placement.go).
	layout    Layout
	rawLayout Layout // as given, before the scenery took the avenue away
	scenes    Scenery
	hud       HUD
	calData   *calData
	cal       *calYear
	calFar    int     // frames in a row in which the last commit was of another year
	slot      float64 // width of the slot each building gets, in columns
	slotSet   bool

	// The sky and the commit on show (see sky.go).
	sky      sky
	season   seasonState
	featured int // index of the commit on show, or -1

	colors    map[string]cell.RGB // author colours
	highlight map[string]bool     // the authors not in grey, or nil

	scenery scenery // stars: fixed, read by Render
	traffic []vehicle
	name    string // the repository's name, for the header
}

// New creates a city that replays h. schedule says, for every frame, how
// many commits are applied by then (see Schedule). fps sets how long
// constructions and demolitions last.
func New(p *plan.Plan, h *history.History, schedule []int, fps int) *City {
	dates := make([]string, len(h.Commits))
	for i := range h.Commits {
		dates[i] = h.Commits[i].Date
	}
	c := &City{
		plan:        p,
		commits:     h.Commits,
		schedule:    schedule,
		files:       make(map[string]struct{}, len(h.Initial)),
		counts:      make(map[string]int),
		fps:         fps,
		buildFrames: framesFor(buildSeconds, fps),
		demoFrames:  framesFor(demoSeconds, fps),
		fadeFrames:  max(minFadeFrames, framesFor(fadeSeconds, fps)),
		maxFloors:   PlainLayout.MaxFloors,
		layout:      PlainLayout,
		rawLayout:   PlainLayout,
		scenes:      AllScenery,
		hud:         DefaultHUD,
		featured:    -1,
		scale:       initialScale,
		target:      initialScale,
		colors:      authorColors(h.Commits),
		scenery:     newScenery(),
		calData:     newCalData(dates),
	}
	for i := 0; i < p.Len(); i++ {
		c.buildings = append(c.buildings, &Building{
			ID: i, Name: p.Names[i], Label: p.Labels[i], District: p.Districts[i],
			Display: p.Labels[i],
			Style:   crc32.ChecksumIEEE([]byte(p.Names[i])),
			Lit:     make(map[uint32]Window),
			members: make(map[string]int),
		})
	}
	for _, f := range h.Initial {
		c.addFile(f)
	}
	for _, b := range c.buildings {
		if b.Files > 0 {
			b.State, b.Ever = Up, true
		}
		b.refreshDisplay()
	}
	return c
}

// framesFor converts seconds to frames, at least 2, rounding halves to the
// even number as the reference program does.
func framesFor(seconds float64, fps int) int {
	return max(2, int(math.RoundToEven(seconds*float64(fps))))
}

// Update advances the city to the given frame (counted from 1): it applies
// the commits the schedule says are due, moves the buildings through their
// states, moves the camera and the sky, and places and animates the
// buildings. Everything that changes over time changes here; drawing only
// reads. A frame past the end of the schedule keeps the last commit.
func (c *City) Update(frame int) {
	if !c.started {
		c.started = true
		c.initScale()
	}
	before := c.applied
	c.applyUntil(c.due(frame), frame)
	c.updateScale(frame)
	c.moveTraffic(frame)
	c.updateSky(before, c.applied, frame >= len(c.schedule))
	c.updateSeason()
	c.updateCalendar()
	c.placeBuildings(frame)
}

// due is the number of commits that must be applied at a frame.
func (c *City) due(frame int) int {
	if len(c.schedule) == 0 {
		return 0
	}
	i := min(max(frame, 1), len(c.schedule)) - 1
	return c.schedule[i]
}

func (c *City) addFile(path string) {
	c.files[path] = struct{}{}
	bid := c.plan.Lookup(path)
	b := c.buildings[bid]
	b.Files++
	b.members[c.plan.Member(path, bid)]++
}

func (c *City) removeFile(path string) {
	if _, ok := c.files[path]; !ok {
		return
	}
	delete(c.files, path)
	bid := c.plan.Lookup(path)
	b := c.buildings[bid]
	b.Files--
	b.members[c.plan.Member(path, bid)]--
}

func (c *City) applyUntil(idx, frame int) {
	idx = min(idx, len(c.commits))
	for c.applied < idx {
		cm := &c.commits[c.applied]
		c.applied++
		c.counts[cm.Author]++
		col, grey := c.Color(cm.Author), c.Dimmed(cm.Author)
		c.spawnVehicle(cm, frame)
		for _, ch := range cm.Changes {
			b := c.buildings[c.plan.Lookup(ch.Path)]
			key := crc32.ChecksumIEEE([]byte(ch.Path))
			if ch.Status == 'D' {
				c.removeFile(ch.Path)
				b.Lit[key] = Window{frame, col, FileDeleted, grey}
			} else {
				// Added, modified or type-changed: the file is there. A file
				// that was not known yet counts as new, but only an
				// addition flashes as one.
				_, known := c.files[ch.Path]
				if !known {
					c.addFile(ch.Path)
				}
				kind := FileModified
				if !known && ch.Status == 'A' {
					kind = FileAdded
				}
				b.Lit[key] = Window{frame, col, kind, grey}
			}
			b.Touch, b.TouchFrame = col, frame
		}
	}
	for _, b := range c.buildings {
		switch {
		case b.Files > 0 && (b.State == Empty || b.State == Demo):
			b.State, b.Since, b.Ever, b.Crane = Build, frame, true, CraneUnset
			c.addEvent(Event{frame, GoingUp, b.ID})
		case b.Files <= 0 && (b.State == Build || b.State == Up):
			b.State, b.Since = Demo, frame
			c.addEvent(Event{frame, ComingDown, b.ID})
		case b.State == Build && frame-b.Since >= c.buildFrames:
			b.State = Up
		case b.State == Demo && frame-b.Since >= c.demoFrames:
			b.State, b.HasX = Empty, false
			clear(b.Lit)
		}
		b.refreshDisplay()
	}
}

func (c *City) addEvent(e Event) {
	c.events = append(c.events, e)
	if len(c.events) > eventsKept {
		c.events = append(c.events[:0], c.events[len(c.events)-eventsTrim:]...)
	}
}

// refreshDisplay recomputes the name to show. It is part of Update, so that
// drawing never changes state.
func (b *Building) refreshDisplay() {
	best, bestN, live := "", 0, 0
	for k, n := range b.members {
		if n <= 0 {
			continue
		}
		if k == "" {
			b.Display = b.Label
			return
		}
		live++
		if live == 1 || n > bestN || (n == bestN && k > best) {
			best, bestN = k, n
		}
	}
	if live == 0 {
		b.Display = b.Label
		return
	}
	curN := b.members[b.lead]
	if !b.hasLead || curN <= 0 || float64(bestN) > float64(curN)*hysteresisFactor+hysteresisSlack {
		b.lead, b.hasLead = best, true
	}
	b.Display = b.lead
	if live > 1 {
		b.Display += "+"
	}
}

// Buildings returns all the buildings, in display order, including the empty
// ones. The slice and its elements belong to the city; do not change them.
func (c *City) Buildings() []*Building { return c.buildings }

// Standing returns the buildings that hold at least one file.
func (c *City) Standing() []*Building {
	var out []*Building
	for _, b := range c.buildings {
		if b.Files > 0 {
			out = append(out, b)
		}
	}
	return out
}

// Applied is the number of commits applied so far.
func (c *City) Applied() int { return c.applied }

// Total is the number of commits in the replay.
func (c *City) Total() int { return len(c.commits) }

// Current is the last commit applied, or nil before the first.
func (c *City) Current() *history.Commit {
	if c.applied == 0 {
		return nil
	}
	return &c.commits[c.applied-1]
}

// FileCount is the number of live files in the city.
func (c *City) FileCount() int { return len(c.files) }

// AuthorCount is how many commits an author has made so far.
func (c *City) AuthorCount(name string) int { return c.counts[name] }

// Author is an author and the number of commits so far.
type Author struct {
	Name    string
	Commits int
}

// Authors returns the n authors with the most commits so far, most first,
// ties broken by name. n <= 0 means all of them.
func (c *City) Authors(n int) []Author {
	out := make([]Author, 0, len(c.counts))
	for name, k := range c.counts {
		out = append(out, Author{name, k})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Commits != out[j].Commits {
			return out[i].Commits > out[j].Commits
		}
		return out[i].Name < out[j].Name
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// Events returns the buildings that went up or came down recently, oldest
// first.
func (c *City) Events() []Event { return c.events }
