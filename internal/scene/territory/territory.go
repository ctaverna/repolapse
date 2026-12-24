// Package territory is the territory map scene. Each group of files of the
// plan is a territory; each file is a tile of its territory, coloured by the
// author who touched it last. The map starts small, grows, and pulls back
// when it would no longer fit, as the city's camera does.
//
// Everything is drawn with terminal cells: a half block (▀) shows two square
// pixels, one above the other, and text takes whole cells.
//
// There are two shapes. With Blocks the tiles of a territory are packed in a
// rectangle; with Colony they grow from a seed into an irregular patch. They
// share everything else.
package territory

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
)

// Shape is how the tiles of a territory are arranged.
type Shape uint8

const (
	// Blocks packs the tiles of a territory in a rectangle.
	Blocks Shape = iota
	// Colony grows the tiles of a territory from a seed, like a colony of
	// bacteria.
	Colony
)

const (
	// halfLife is the half-life of vitality, in days of history.
	halfLife = 30.0
	// vitalityPercentile is the share of the vitality values of the whole
	// history that stay below full vitality.
	vitalityPercentile = 0.95
	// vitalitySamples is the most commits at which vitality is sampled to set
	// its scale.
	vitalitySamples = 2000
	// fadeDays is the time constant of the fade of a tile toward grey, in
	// days of history.
	fadeDays = 180.0
	// flashSeconds is how long a touched tile flashes, and deadSeconds how
	// long a deleted tile stays dark before it goes.
	flashSeconds = 0.8
	deadSeconds  = 0.4
	// holdSeconds and summaryHoldSeconds: how long the last picture stays,
	// without and with the summary, as for the city.
	holdSeconds        = 3
	summaryHoldSeconds = 12
)

// tile is one file on the map.
type tile struct {
	path    string
	group   int
	author  int     // index into Map.colors; -1 for a file that was there before the replay
	day     float64 // history day of the last touch
	touched int     // replay index of the commit of the last touch, -1 before the replay
	frame   int     // frame of the last touch, 0 before the replay
	added   bool    // the last touch added the file
	dead    int     // frame the file was deleted, 0 while it lives
	site    int     // colony site, -1 when none
}

// group is one territory.
type group struct {
	name string // the name of the plan, for the plain output
	// display is the name on the label: for a group of several sibling
	// folders, the biggest of them now, with a "+" when there are others,
	// as the city names its buildings.
	display string
	members map[string]int
	lead    string
	tiles   []*tile // in order of birth; dead tiles stay until they go
	live    int     // tiles that are not dead

	vit    float64         // vitality at vday
	vday   float64         // day vitality was last brought to
	recent map[int]float64 // decayed touches per author, at vday
}

// Map is the scene.
type Map struct {
	shape    Shape
	hud      HUD
	commits  []history.Commit
	schedule []int
	fps      int
	plan     *plan.Plan
	name     string

	days    []float64 // history day of each commit
	authors []string  // index to name
	aidx    map[string]int
	colors  []cell.RGB // index to colour, in grey for the authors that are not highlighted
	base    []cell.RGB // index to the author's own colour
	grey    []bool     // index to whether a highlight draws the author in grey
	counts  []int      // commits applied, per author
	seen    []int      // authors in the order they were first seen

	groups  []*group
	files   map[string]*tile
	applied int
	frame   int
	vscale  float64 // vitality that counts as full

	// The view: the scale level and the size of the map on screen, in
	// pixels, easing toward what the map needs.
	w, h   int
	level  int
	rw, rh float64
	sized  bool

	calendar *skyline.CalendarPanel
	scenery  Scenery
	col      *colony   // the plane of the colony shape, nil for blocks
	pending  []*tile   // colony tiles that are waiting for a site
	aff      *affinity // what the colonies changed together, nil for blocks
	side     []int     // the side each colony slides to when it is blocked
}

// SetHighlight draws the authors called names in their colour and every other
// author in grey. The names are the authors as the history spells them:
// several spellings of one name can be given. No name, or only an empty one,
// turns the highlight off.
func (m *Map) SetHighlight(names ...string) {
	on := map[string]bool{}
	for _, n := range names {
		if n != "" {
			on[n] = true
		}
	}
	for i, a := range m.authors {
		m.grey[i] = len(on) > 0 && !on[a]
		if m.grey[i] {
			m.colors[i] = skyline.Grey(m.base[i])
		} else {
			m.colors[i] = m.base[i]
		}
	}
}

// New makes the map of a history. schedule says, for every frame, how many
// commits are applied by then (see skyline.Schedule).
func New(p *plan.Plan, h *history.History, schedule []int, fps int, shape Shape) *Map {
	m := &Map{
		shape: shape, hud: DefaultHUD, scenery: AllScenery, commits: h.Commits, schedule: schedule, fps: max(1, fps), plan: p,
		aidx: make(map[string]int), files: make(map[string]*tile), w: 120, h: 40,
	}
	m.days = make([]float64, len(h.Commits))
	for i := range h.Commits {
		m.days[i] = dayOf(h.Commits[i].Date)
		if i > 0 && m.days[i] == 0 {
			m.days[i] = m.days[i-1]
		}
	}
	cols := skyline.AuthorColors(h.Commits)
	for i := range h.Commits {
		a := h.Commits[i].Author
		if _, ok := m.aidx[a]; !ok {
			m.aidx[a] = len(m.authors)
			m.authors = append(m.authors, a)
			m.colors = append(m.colors, cols[a])
		}
	}
	m.base = append([]cell.RGB(nil), m.colors...)
	m.grey = make([]bool, len(m.colors))
	m.counts = make([]int, len(m.authors))
	m.calendar = skyline.NewCalendarPanel(h.Commits, m.fps)
	for i := 0; i < p.Len(); i++ {
		n := territoryName(p, i)
		m.groups = append(m.groups, &group{name: n, display: n, members: make(map[string]int), recent: make(map[int]float64)})
	}
	if shape == Colony {
		m.col = newColony(p, h, len(m.groups))
		m.aff = newAffinity(len(m.groups))
		m.side = make([]int, len(m.groups))
		for i := range m.side {
			m.side[i] = 1
		}
	}
	m.vscale = vitalityScale(p, h, m.days)
	day0 := 0.0
	if len(m.days) > 0 {
		day0 = m.days[0]
	}
	for _, f := range h.Initial {
		m.add(f, -1, -1, day0, 0, false)
	}
	return m
}

// territoryName is the label of a group of the plan, with its district in
// front when another group has the same label, so that two territories are
// never both called "src".
func territoryName(p *plan.Plan, i int) string {
	l := p.Labels[i]
	for j := range p.Labels {
		if j != i && p.Labels[j] == l {
			// The name of the plan, such as "src/bin/[cleardbdir..pg_version]",
			// without the folders above the last two parts.
			parts := strings.Split(p.Names[i], "/")
			return strings.Join(parts[max(0, len(parts)-2):], "/")
		}
	}
	return l
}

// SetName tells the map what the repository is called, for the header and
// the summary.
func (m *Map) SetName(name string) { m.name = name }

// dayOf is the number of days from 1970 to a date such as "2005-06-15", or 0.
func dayOf(date string) float64 {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 0
	}
	return float64(t.Unix()) / 86400
}

// decay is the share of a value that is left after dt days.
func decay(dt float64) float64 {
	if dt <= 0 {
		return 1
	}
	return math.Exp2(-dt / halfLife)
}

// touch counts one touch of a group by an author on a day.
func (g *group) touch(author int, day float64) {
	if day > g.vday {
		k := decay(day - g.vday)
		g.vit *= k
		for a, v := range g.recent {
			if v *= k; v < 1e-3 {
				delete(g.recent, a)
			} else {
				g.recent[a] = v
			}
		}
		g.vday = day
	}
	g.vit++
	if author >= 0 {
		g.recent[author]++
	}
}

// The lead member of a group changes only when another is clearly bigger, so
// that a label does not flicker between two names of the same size.
const (
	leadFactor = 1.25
	leadSlack  = 2
)

// refreshDisplay recomputes the name on the label of a group.
func (g *group) refreshDisplay() {
	best, bestN, live := "", 0, 0
	for k, n := range g.members {
		if n <= 0 {
			continue
		}
		if k == "" {
			g.display = g.name
			return
		}
		live++
		if live == 1 || n > bestN || (n == bestN && k > best) {
			best, bestN = k, n
		}
	}
	if live == 0 {
		g.display = g.name
		return
	}
	if cur := g.members[g.lead]; g.lead == "" || cur <= 0 || float64(bestN) > float64(cur)*leadFactor+leadSlack {
		g.lead = best
	}
	g.display = g.lead
	if live > 1 {
		g.display += "+"
	}
}

// deadWithSite is the oldest tile of a deleted file of the group that still
// holds a colony site, or nil.
func (g *group) deadWithSite() *tile {
	if len(g.tiles) == g.live {
		return nil
	}
	for _, t := range g.tiles {
		if t.dead > 0 && t.site >= 0 {
			return t
		}
	}
	return nil
}

// vitalityAt is the vitality of a group on a day.
func (g *group) vitalityAt(day float64) float64 { return g.vit * decay(day-g.vday) }

// leader is the author with the most recent touches of a group, -1 if none.
func (g *group) leader() int {
	best, who := 0.0, -1
	for a, v := range g.recent {
		if v > best || (v == best && a < who) {
			best, who = v, a
		}
	}
	return who
}

// vitalityScale replays the touches of a history, without drawing, and
// returns the vitality that counts as full: a high percentile of the values
// the territories take after each commit.
func vitalityScale(p *plan.Plan, h *history.History, days []float64) float64 {
	n := len(h.Commits)
	if n == 0 {
		return 1
	}
	gs := make([]*group, p.Len())
	for i := range gs {
		gs[i] = &group{recent: make(map[int]float64)}
	}
	live := make([]int, p.Len())
	known := make(map[string]bool, len(h.Initial))
	for _, f := range h.Initial {
		known[f] = true
		live[p.Lookup(f)]++
	}
	stride := max(1, n/vitalitySamples)
	var vals []float64
	for i := range h.Commits {
		for _, ch := range h.Commits[i].Changes {
			g := p.Lookup(ch.Path)
			gs[g].touch(-1, days[i])
			switch {
			case ch.Status == 'D' && known[ch.Path]:
				delete(known, ch.Path)
				live[g]--
			case ch.Status != 'D' && !known[ch.Path]:
				known[ch.Path] = true
				live[g]++
			}
		}
		if i%stride == 0 || i == n-1 {
			for j, g := range gs {
				if live[j] > 0 {
					vals = append(vals, g.vitalityAt(days[i]))
				}
			}
		}
	}
	if len(vals) == 0 {
		return 1
	}
	sort.Float64s(vals)
	v := vals[min(len(vals)-1, int(float64(len(vals))*vitalityPercentile))]
	return max(v, 1)
}

// add puts a file on the map, or touches it if it is there.
func (m *Map) add(path string, author, idx int, day float64, frame int, added bool) {
	if t, ok := m.files[path]; ok {
		t.author, t.day, t.touched, t.frame, t.added = author, day, idx, frame, false
		return
	}
	gi := m.plan.Lookup(path)
	g := m.groups[gi]
	t := &tile{path: path, group: gi, author: author, day: day, touched: idx, frame: frame, added: added, site: -1}
	if m.col != nil {
		if d := g.deadWithSite(); d != nil {
			// A file deleted a moment ago leaves its site to the new one, so
			// that a commit that moves files keeps the colony in its shape
			// instead of growing it around the dead.
			t.site, d.site = d.site, -1
			m.col.at[t.site] = t
		} else if t.site = m.col.place(gi); t.site >= 0 {
			m.col.at[t.site] = t
		} else {
			// No room now (the plane is full of the tiles of files just
			// deleted): it gets a site when one is freed.
			m.pending = append(m.pending, t)
		}
	}
	g.tiles = append(g.tiles, t)
	g.live++
	g.members[m.plan.Member(path, gi)]++
	g.refreshDisplay()
	m.files[path] = t
}

// remove marks a file as deleted; its tile goes a little later.
func (m *Map) remove(path string, frame int) {
	t, ok := m.files[path]
	if !ok {
		return
	}
	delete(m.files, path)
	t.dead = max(frame, 1)
	g := m.groups[t.group]
	g.live--
	g.members[m.plan.Member(path, t.group)]--
	g.refreshDisplay()
}

// due is the number of commits that must be applied at a frame.
func (m *Map) due(frame int) int {
	if len(m.schedule) == 0 {
		return 0
	}
	return m.schedule[min(max(frame, 1), len(m.schedule))-1]
}

// flashFrames is how many frames a touched tile flashes; deadFrames how many
// a deleted tile stays.
func (m *Map) flashFrames() int { return max(2, int(math.Round(flashSeconds*float64(m.fps)))) }
func (m *Map) deadFrames() int  { return max(2, int(math.Round(deadSeconds*float64(m.fps)))) }

// Update advances the map to a frame: it applies the commits that are due,
// takes away the tiles of deleted files whose time is up, and moves the view.
// Drawing only reads.
func (m *Map) Update(frame int) {
	m.frame = frame
	idx := min(m.due(frame), len(m.commits))
	for m.applied < idx {
		i := m.applied
		cm := &m.commits[i]
		m.applied++
		a := m.aidx[cm.Author]
		if m.counts[a] == 0 {
			m.seen = append(m.seen, a)
		}
		m.counts[a]++
		// Deletions first, so that the files a commit moves can take the
		// sites of the files it deletes.
		var set []int
		seen := map[int]bool{}
		for _, ch := range cm.Changes {
			gi := m.plan.Lookup(ch.Path)
			m.groups[gi].touch(a, m.days[i])
			if !seen[gi] {
				seen[gi] = true
				set = append(set, gi)
			}
			if ch.Status == 'D' {
				m.remove(ch.Path, frame)
			}
		}
		if m.aff != nil {
			m.aff.add(set, m.days[i])
		}
		for _, ch := range cm.Changes {
			if ch.Status == 'D' {
				continue
			}
			_, known := m.files[ch.Path]
			m.add(ch.Path, a, i, m.days[i], frame, !known && ch.Status == 'A')
		}
	}
	m.sweep(frame)
	m.attract(frame)
	m.calendar.Update(m.Current())
	m.fit(false)
}

// sweep takes away the tiles of deleted files whose time is up.
func (m *Map) sweep(frame int) {
	limit := m.deadFrames()
	freed := false
	defer func() {
		if freed {
			m.placePending()
		}
	}()
	for _, g := range m.groups {
		if len(g.tiles) == g.live {
			continue
		}
		kept := g.tiles[:0]
		for _, t := range g.tiles {
			if t.dead > 0 && frame-t.dead >= limit {
				if m.col != nil && t.site >= 0 {
					m.col.free(t.group, t.site)
					freed = true
				}
				continue
			}
			kept = append(kept, t)
		}
		clear(g.tiles[len(kept):])
		g.tiles = kept
	}
}

// placePending gives sites to the tiles that had none, in the order they
// came, while there is room. A group that finds none waits for the next
// sites to be freed.
func (m *Map) placePending() {
	full := map[int]bool{}
	kept := m.pending[:0]
	for _, t := range m.pending {
		if t.dead > 0 {
			continue
		}
		if !full[t.group] {
			if t.site = m.col.place(t.group); t.site >= 0 {
				m.col.at[t.site] = t
				continue
			}
			full[t.group] = true
		}
		kept = append(kept, t)
	}
	clear(m.pending[len(kept):])
	m.pending = kept
}

// day is the history day of the last commit applied.
func (m *Map) day() float64 {
	if m.applied == 0 {
		if len(m.days) > 0 {
			return m.days[0]
		}
		return 0
	}
	return m.days[m.applied-1]
}

// Vitality is the vitality of a territory now, from 0 to 1.
func (m *Map) Vitality(gi int) float64 {
	return min(1, m.groups[gi].vitalityAt(m.day())/m.vscale)
}

// Territory is what the plain output says of a territory.
type Territory struct {
	Name     string
	Files    int
	Vitality float64 // 0 to 1
}

// Territories lists the territories that have files, in plan order.
func (m *Map) Territories() []Territory {
	var out []Territory
	for i, g := range m.groups {
		if g.live > 0 {
			out = append(out, Territory{g.name, g.live, m.Vitality(i)})
		}
	}
	return out
}

// Current is the last commit applied, nil before the first one.
func (m *Map) Current() *history.Commit {
	if m.applied == 0 {
		return nil
	}
	return &m.commits[m.applied-1]
}

// Applied is the number of commits applied.
func (m *Map) Applied() int { return m.applied }

// FileCount is the number of files on the map.
func (m *Map) FileCount() int { return len(m.files) }

// living is the number of territories with files.
func (m *Map) living() int {
	n := 0
	for _, g := range m.groups {
		if g.live > 0 {
			n++
		}
	}
	return n
}

// HoldFrames is the number of frames the last picture stays on screen.
func (m *Map) HoldFrames() int {
	if m.hud.Has(Summary) {
		return summaryHoldSeconds * m.fps
	}
	return holdSeconds * m.fps
}

// held reports whether a frame comes after the replay.
func (m *Map) held(frame int) bool { return len(m.schedule) > 0 && frame > len(m.schedule) }

// Summary is the line that says what the replay showed.
func (m *Map) Summary(name string) string {
	return skyline.Clean(name) + ": " + skyline.Group(len(m.commits)) + " commits, " + skyline.Group(len(m.seen)) +
		" authors, " + skyline.Group(m.FileCount()) + " files in " + skyline.Group(m.living()) + " territories."
}

// topAuthors are the authors with the most commits so far, most first, ties
// broken by name, as the city orders them.
func (m *Map) topAuthors(n int) []int {
	out := append([]int(nil), m.seen...)
	sort.Slice(out, func(i, j int) bool {
		if m.counts[out[i]] != m.counts[out[j]] {
			return m.counts[out[i]] > m.counts[out[j]]
		}
		return m.authors[out[i]] < m.authors[out[j]]
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// Authors returns the n authors with the most commits so far, most first,
// ties broken by name. n <= 0 means all of them.
func (m *Map) Authors(n int) []skyline.Author {
	var out []skyline.Author
	for _, a := range m.topAuthors(n) {
		out = append(out, skyline.Author{Name: m.authors[a], Commits: m.counts[a]})
	}
	return out
}

// Total is the number of commits of the replay.
func (m *Map) Total() int { return len(m.commits) }

// Scale says how large a file is drawn: for blocks "WxH" pixels a tile, or
// "1/N" when a pixel stands for N files; for colonies the pixels a site
// takes a side, with two decimals.
func (m *Map) Scale() string {
	if m.col != nil {
		return strconv.FormatFloat(m.col.scale, 'f', 2, 64)
	}
	ts := m.size(m.level)
	if ts.per > 1 {
		return "1/" + strconv.Itoa(ts.per)
	}
	return strconv.Itoa(ts.w) + "x" + strconv.Itoa(ts.h)
}
