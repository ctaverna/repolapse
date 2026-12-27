// Package plan chooses the buildings of the city.
//
// The plan is a fixed partition of every path the replay will ever see into
// a handful of buildings (about twenty), computed once, before the replay,
// from the whole history. Because it is fixed, buildings do not jump around
// as files come and go.
package plan

import (
	"sort"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

const (
	// DefaultTarget is the number of buildings the plan aims for.
	DefaultTarget = 20
	// MinBuildings and MaxBuildings are the accepted range.
	MinBuildings = 12
	MaxBuildings = 30

	// stopAbove ends the threshold search once a threshold gives more
	// buildings than this: lower thresholds only give more.
	stopAbove = 34
	// outOfRangePenalty makes any plan outside the accepted range lose
	// against any plan inside it.
	outOfRangePenalty = 100
	// thresholdStep is the factor by which the threshold shrinks at each try.
	thresholdStep = 1.12
	// smallShare: a leaf lighter than this share of the threshold is "small"
	// and is grouped with its siblings.
	smallShare = 0.3
	// sampleBudget is the number of times peaks are sampled during the replay.
	sampleBudget = 400
)

type kind uint8

const (
	kindTree    kind = iota // a whole directory subtree
	kindSelf                // the files directly inside a directory
	kindGroup               // several small sibling directories
	kindMisc                // small directories from different places, packed together
	kindSuburbs             // what is left, lighter than any other building
)

type meta struct {
	kind kind
	dir  string
}

type member struct {
	kind kind // kindTree or kindSelf
	dir  string
}

type group struct {
	name    string
	meta    meta
	members []member
}

// Plan is the partition of paths into buildings. Buildings are numbered in
// display order, 0 to Len()-1. A Plan is not safe for concurrent use: Lookup
// and Member keep caches.
type Plan struct {
	// Names are the building names used by the plain output, in order.
	Names []string
	// Districts holds, for each building, the neighbourhood it stands in.
	Districts []string
	// Labels holds, for each building, its static label.
	Labels []string

	meta     []meta
	treeMap  map[string]int
	selfMap  map[string]int
	fallback int
	cache    map[string]int
	mcache   map[string]string
}

// Len returns the number of buildings.
func (p *Plan) Len() int { return len(p.Names) }

// peaks holds what the plan needs to know about the history.
type peaks struct {
	psub     map[string]int      // peak number of files in a subtree
	pdirect  map[string]int      // peak number of files directly in a directory
	children map[string][]string // child directories, sorted
}

// Build chooses the buildings for a history. target is the number of
// buildings to aim for; zero or less means DefaultTarget.
func Build(h *history.History, target int) *Plan {
	if target <= 0 {
		target = DefaultTarget
	}
	pk := measure(h)

	var best []group
	bestScore := -1
	total := max(1, pk.psub[""])
	for t := float64(total); t >= 2; t /= thresholdStep {
		groups := pk.attempt(t)
		n := len(groups)
		score := abs(n - target)
		if n > MaxBuildings || n < MinBuildings {
			score += outOfRangePenalty
		}
		if bestScore < 0 || score < bestScore {
			bestScore, best = score, groups
		}
		if n > stopAbove {
			break
		}
	}
	if best == nil {
		best = []group{{
			name:    "suburbs",
			meta:    meta{kindSuburbs, ""},
			members: []member{{kindTree, ""}},
		}}
	}
	return finish(best)
}

// ancestors returns the directories that contain path, from the root ("")
// down to its own directory: "a/b/f" gives "", "a", "a/b".
func ancestors(path string) []string {
	out := make([]string, 1, 4)
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			out = append(out, path[:i])
		}
	}
	return out
}

// measure replays the history and records, for every directory, the most
// files it ever held. Peaks are sampled every few commits, so that a
// directory that exists only for a moment (added and removed again) does not
// get a building.
func measure(h *history.History) *peaks {
	sub := make(map[string]int)
	direct := make(map[string]int)
	psub := make(map[string]int)
	pdirect := make(map[string]int)
	kids := make(map[string]map[string]struct{})
	live := make(map[string]struct{})
	dirty := make(map[string]struct{})

	touch := func(path string, d int) {
		anc := ancestors(path)
		for k, a := range anc {
			sub[a] += d
			dirty[a] = struct{}{}
			// A path that starts with a slash has the root twice in its ancestors:
			// the root is not its own child, or the cut of the tree would never end.
			if k > 0 && a != anc[k-1] {
				parent := anc[k-1]
				set := kids[parent]
				if set == nil {
					set = make(map[string]struct{})
					kids[parent] = set
				}
				set[a] = struct{}{}
			}
		}
		direct[anc[len(anc)-1]] += d
	}
	sample := func() {
		for a := range dirty {
			psub[a] = max(psub[a], sub[a])
			pdirect[a] = max(pdirect[a], direct[a])
		}
		clear(dirty)
	}

	for _, f := range h.Initial {
		if _, ok := live[f]; ok {
			continue
		}
		live[f] = struct{}{}
		touch(f, 1)
	}
	sample()

	every := max(1, len(h.Commits)/sampleBudget)
	for i := range h.Commits {
		for _, c := range h.Commits[i].Changes {
			_, isLive := live[c.Path]
			switch {
			case c.Status == 'D':
				if isLive {
					delete(live, c.Path)
					touch(c.Path, -1)
				}
			case !isLive:
				live[c.Path] = struct{}{}
				touch(c.Path, 1)
			}
		}
		if i%every == every-1 || i == len(h.Commits)-1 {
			sample()
		}
	}

	children := make(map[string][]string, len(kids))
	for parent, set := range kids {
		names := make([]string, 0, len(set))
		for c := range set {
			names = append(names, c)
		}
		sort.Strings(names)
		children[parent] = names
	}
	return &peaks{psub: psub, pdirect: pdirect, children: children}
}

type leaf struct {
	kind   kind
	dir    string
	weight int
	parent string
}

// attempt cuts the tree with one threshold. A directory heavier than the
// threshold that has subdirectories is split into them, plus a "self"
// building for the files directly inside it. Light leaves are grouped with
// their siblings, and what stays too light goes to the suburbs.
func (pk *peaks) attempt(t float64) []group {
	var leaves []leaf
	type item struct{ dir, parent string }
	stack := []item{{"", ""}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		kids := pk.children[it.dir]
		if float64(pk.psub[it.dir]) > t && len(kids) > 0 {
			for i := len(kids) - 1; i >= 0; i-- {
				stack = append(stack, item{kids[i], it.dir})
			}
			if w := pk.pdirect[it.dir]; w > 0 {
				leaves = append(leaves, leaf{kindSelf, it.dir, w, it.dir})
			}
		} else {
			leaves = append(leaves, leaf{kindTree, it.dir, pk.psub[it.dir], it.parent})
		}
	}

	tmin := t * smallShare
	var groups []group
	small := make(map[string][]leaf)
	for _, l := range leaves {
		if float64(l.weight) < tmin {
			small[l.parent] = append(small[l.parent], l)
			continue
		}
		if l.kind == kindSelf {
			name := "(root files)"
			if l.dir != "" {
				name = l.dir + "/*"
			}
			groups = append(groups, group{name, meta{kindSelf, l.dir}, []member{{kindSelf, l.dir}}})
		} else {
			name := l.dir
			if name == "" {
				name = "(root)"
			}
			groups = append(groups, group{name, meta{kindTree, l.dir}, []member{{kindTree, l.dir}}})
		}
	}

	parents := make([]string, 0, len(small))
	for p := range small {
		parents = append(parents, p)
	}
	sort.Strings(parents)

	// Small leaves are packed, parent by parent, in groups of at most T
	// files. A group that is heavy enough becomes a building. What is left
	// over, from every parent, is packed again across parents, so that the
	// suburbs only ever hold a remainder lighter than any other building.
	var leftovers []leaf
	for _, par := range parents {
		items := small[par]
		sort.SliceStable(items, func(i, j int) bool { return items[i].dir < items[j].dir })
		chunks := pack(items, t)
		for _, ch := range chunks {
			if float64(ch.weight) < tmin {
				leftovers = append(leftovers, ch.items...)
				continue
			}
			name := "(other)"
			if len(chunks) > 1 {
				name = rangeName(ch.items)
			}
			if par != "" {
				name = par + "/" + name
			}
			groups = append(groups, group{name, meta{kindGroup, par}, members(ch.items)})
		}
	}

	var suburbs []member
	miscChunks := pack(leftovers, t)
	lastMisc := -1
	for _, ch := range miscChunks {
		if float64(ch.weight) < tmin {
			// A remainder: it joins the last packed group when there is one,
			// and is the suburbs only when there is nothing else to join.
			if lastMisc >= 0 {
				groups[lastMisc].members = append(groups[lastMisc].members, members(ch.items)...)
			} else {
				suburbs = append(suburbs, members(ch.items)...)
			}
			continue
		}
		name := "misc/(other)"
		if len(miscChunks) > 1 {
			name = "misc/" + rangeName(ch.items)
		}
		groups = append(groups, group{name, meta{kindMisc, ""}, members(ch.items)})
		lastMisc = len(groups) - 1
	}
	if len(suburbs) > 0 {
		groups = append(groups, group{"suburbs", meta{kindSuburbs, ""}, suburbs})
	}
	return groups
}

type chunk struct {
	items  []leaf
	weight int
}

// pack cuts a list of leaves, in order, into runs that weigh at most t each.
func pack(items []leaf, t float64) []chunk {
	var chunks []chunk
	var cur []leaf
	w := 0
	for _, it := range items {
		if len(cur) > 0 && float64(w+it.weight) > t {
			chunks = append(chunks, chunk{cur, w})
			cur, w = nil, 0
		}
		cur = append(cur, it)
		w += it.weight
	}
	if len(cur) > 0 {
		chunks = append(chunks, chunk{cur, w})
	}
	return chunks
}

func members(items []leaf) []member {
	ms := make([]member, len(items))
	for i, it := range items {
		ms[i] = member{it.kind, it.dir}
	}
	return ms
}

// rangeName is "[first..last]", from the names of the directories in a run.
func rangeName(items []leaf) string {
	var names []string
	for _, m := range items {
		if m.kind == kindTree {
			names = append(names, lastSegment(m.dir))
		}
	}
	if len(names) == 0 {
		names = []string{"*"}
	}
	return "[" + names[0] + ".." + names[len(names)-1] + "]"
}

// finish orders the buildings by district and then by name, so that
// neighbourhoods stand together and the suburbs sit at the edge of town, and
// builds the lookup tables.
func finish(groups []group) *Plan {
	key := func(g group) (bool, string, string) {
		return g.name == "suburbs", districtOf(g.meta), strings.ReplaceAll(g.name, "(", "~")
	}
	sort.SliceStable(groups, func(i, j int) bool {
		si, di, ni := key(groups[i])
		sj, dj, nj := key(groups[j])
		if si != sj {
			return !si
		}
		if di != dj {
			return di < dj
		}
		return ni < nj
	})

	p := &Plan{
		treeMap: make(map[string]int),
		selfMap: make(map[string]int),
		cache:   make(map[string]int),
		mcache:  make(map[string]string),
	}
	for bid, g := range groups {
		p.Names = append(p.Names, g.name)
		p.meta = append(p.meta, g.meta)
		p.Districts = append(p.Districts, districtOf(g.meta))
		p.Labels = append(p.Labels, staticLabel(g.meta))
		for _, m := range g.members {
			if m.kind == kindTree {
				p.treeMap[m.dir] = bid
			} else {
				p.selfMap[m.dir] = bid
			}
		}
	}
	p.fallback = len(p.Names) - 1
	return p
}

// Lookup returns the building a path belongs to. It never fails: a path the
// plan has not seen goes to the nearest enclosing building, or to the last
// one.
func (p *Plan) Lookup(path string) int {
	if b, ok := p.cache[path]; ok {
		return b
	}
	anc := ancestors(path)
	b, ok := p.selfMap[anc[len(anc)-1]]
	if !ok {
		b = p.fallback
		for i := len(anc) - 1; i >= 0; i-- {
			if v, found := p.treeMap[anc[i]]; found {
				b = v
				break
			}
		}
	}
	p.cache[path] = b
	return b
}

// Member returns, for a building that groups several sibling directories,
// the sibling a path belongs to. It is used to name the building after what
// it holds at the moment. For any other building it returns "".
func (p *Plan) Member(path string, bid int) string {
	if m, ok := p.mcache[path]; ok {
		return m
	}
	m := ""
	switch mt := p.meta[bid]; mt.kind {
	case kindGroup:
		rel := path
		if mt.dir != "" && len(path) > len(mt.dir) {
			rel = path[len(mt.dir)+1:]
		}
		if i := strings.IndexByte(rel, '/'); i >= 0 {
			m = rel[:i]
		} else {
			m = lastSegment(mt.dir)
		}
	case kindMisc:
		// The member is the directory that brought this path into the
		// building: its own directory when it is one of the members, else
		// the nearest enclosing one.
		anc := ancestors(path)
		if b, ok := p.selfMap[anc[len(anc)-1]]; ok && b == bid {
			m = lastSegment(anc[len(anc)-1])
		} else {
			for i := len(anc) - 1; i >= 0; i-- {
				if b, ok := p.treeMap[anc[i]]; ok && b == bid {
					m = lastSegment(anc[i])
					break
				}
			}
		}
	}
	if m == "" && (p.meta[bid].kind == kindMisc || (p.meta[bid].kind == kindGroup && p.meta[bid].dir == "")) {
		m = "(root)" // files at the top of the repository
	}
	p.mcache[path] = m
	return m
}

// districtOf is the neighbourhood a building stands in: the directory that
// contains it.
func districtOf(m meta) string {
	switch m.kind {
	case kindSuburbs:
		return "suburbs"
	case kindMisc:
		return "misc"
	case kindGroup:
		if m.dir == "" {
			return "misc"
		}
		return m.dir
	case kindSelf:
		if i := strings.LastIndexByte(m.dir, '/'); i >= 0 {
			return m.dir[:i]
		}
		if m.dir == "" {
			return "/"
		}
		return m.dir
	default:
		if i := strings.LastIndexByte(m.dir, '/'); i >= 0 {
			return m.dir[:i]
		}
		return m.dir
	}
}

func staticLabel(m meta) string {
	switch {
	case m.kind == kindSuburbs:
		return "suburbs"
	case m.kind == kindMisc || (m.kind == kindGroup && m.dir == ""):
		return "misc"
	case m.dir == "":
		return "/"
	}
	return lastSegment(m.dir)
}

func lastSegment(dir string) string {
	if i := strings.LastIndexByte(dir, '/'); i >= 0 {
		return dir[i+1:]
	}
	return dir
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
