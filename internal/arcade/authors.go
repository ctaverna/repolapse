package arcade

import (
	"math"
	"sort"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
)

// The rules of the authors view.
const (
	// maxLanes is the most people that have a shaft at one time (R4.3).
	maxLanes = 13
	// minSilence and silenceShare give the silence that closes a stretch of work:
	// the larger of minSilence intervals and the number of intervals over silenceShare.
	minSilence   = 14
	silenceShare = 22
	// minSpan is the shortest shaft, in intervals, and spanTail the intervals a
	// shaft goes on after the last commit of a stretch of work.
	minSpan  = 12
	spanTail = 2
	// spanGap is the intervals kept free between two stretches of work in one lane.
	spanGap = 5
	// smallSpan is the commits under which a stretch of work gets no lane of its
	// own, when there are more people than lanes.
	smallSpan = 3
	// pauseDays and pauseIntervals give the pause that stops a dig: longer than
	// the larger of the two.
	pauseDays      = 14
	pauseIntervals = 10
	// pauseKeep is the intervals of a pause before the dig stops, so that the
	// work just done shows.
	pauseKeep = 3
	// tunnelWindow is the intervals in which at most one tunnel is made, and
	// tunnelMin the files in common it takes.
	tunnelWindow = 9
	tunnelMin    = 3
	// tunnelReach is how far apart, in intervals, two changes to a file can be
	// to join the shafts of their authors: this interval and the next.
	tunnelReach = 1
	// tunnelBigCommit is the changes over which a commit is a mass edit that joins nothing.
	tunnelBigCommit = 25
	// topKinds is the types of file a cell of crystals names.
	topKinds = 3
	// otherPeople is the people named for the shaft of the other authors.
	otherPeople = 4
	// captionRunes is the longest subject kept for the caption.
	captionRunes = 72
)

// Authors is the data of the authors view.
type Authors struct {
	// Lanes are the shafts, from left to right. The last one is the shaft of
	// the other authors when there are more people than lanes.
	Lanes []Lane `json:"lanes"`
	// Cells holds, for each interval, the crystals of each lane that worked:
	// the lane, the number of changes, then up to three pairs of type of file
	// and number of changes of that type.
	Cells [][][]int `json:"cells"`
	// Others holds, for each interval, the people of the shaft of the other
	// authors who worked, the most active first, at most four.
	Others [][]int `json:"others"`
	// Tunnels join two lanes: the interval, the lanes and the files in common.
	Tunnels [][4]int `json:"tunnels"`
	// Pauses are stretches in which a dig stopped: the lane, the first
	// interval, the interval after the last, and the days with no commit.
	Pauses [][4]int `json:"pauses"`
	// Kinds are the names of the types of file.
	Kinds []string `json:"kinds"`
	// People is the number of people in the history, Shown the number that
	// have a shaft for at least a time.
	People int `json:"people"`
	Shown  int `json:"shown"`
	// Keywords are the words printed in the shafts.
	Keywords []Keyword `json:"keywords"`
}

// Lane is one shaft.
type Lane struct {
	// Spans are the stretches of work that the shaft holds, in order: the
	// first interval, the last, the person (-1 for the other authors) and the commits.
	Spans [][4]int `json:"spans"`
	// Digs are the intervals in which the dig is open, as pairs of first and
	// last interval. They are those of the spans, less the pauses.
	Digs []int `json:"digs"`
	// Work holds the commits of each interval that has any, as pairs of
	// interval and commits.
	Work []int `json:"work"`
}

// span is a stretch of work of one person.
type span struct {
	person         int
	first, last    int // intervals of the first and the last commit
	from, to       int // intervals of the shaft, once placed
	commits, lane  int
	placed         bool
	weight, length float64
}

// buildAuthors makes the data of the authors view.
func buildAuthors(h *history.History, tl Timeline, people People, highlight int) Authors {
	n := tl.Count
	perPerson := commitsByPerson(people, tl)
	spans := stretchesOfWork(perPerson, n, len(people.Names) <= maxLanes)
	laneCount := min(len(people.Names), maxLanes)
	hasOthers := len(people.Names) > maxLanes
	placeSpans(spans, laneCount, n, !hasOthers, highlight)

	// The lanes that hold a span, in order, and the shaft of the other authors
	// last, when some commit has no shaft: a lane with nothing in it is not made.
	laneOf := make([][]int, len(people.Names)) // person, interval -> old lane
	for a := range laneOf {
		laneOf[a] = make([]int, n)
		for b := range laneOf[a] {
			laneOf[a][b] = laneCount // the other authors
		}
	}
	used := make([]bool, laneCount+1)
	shown := map[int]bool{}
	for _, s := range spans {
		if !s.placed {
			continue
		}
		used[s.lane] = true
		shown[s.person] = true
		for b := s.from; b <= s.to; b++ {
			laneOf[s.person][b] = s.lane
		}
	}
	if hasOthers {
		for i := range h.Commits {
			if laneOf[people.Of[i]][tl.Of[i]] == laneCount {
				used[laneCount] = true
				break
			}
		}
	}
	renumber := make([]int, laneCount+1)
	lanes := 0
	for l := range used {
		if used[l] {
			renumber[l] = lanes
			lanes++
		}
	}
	othersLane := -1
	if hasOthers && used[laneCount] {
		othersLane = renumber[laneCount]
	}

	a := Authors{
		Lanes:  make([]Lane, lanes),
		Cells:  make([][][]int, n),
		Others: make([][]int, n),
		Kinds:  KindNames[:],
		People: len(people.Names),
		Shown:  len(shown),
	}
	for _, s := range spans {
		if s.placed {
			l := renumber[s.lane]
			a.Lanes[l].Spans = append(a.Lanes[l].Spans, [4]int{s.from, s.to, s.person, s.commits})
		}
	}
	if othersLane >= 0 {
		a.Lanes[othersLane].Spans = [][4]int{{0, n - 1, -1, 0}}
	}
	for l := range a.Lanes {
		sort.Slice(a.Lanes[l].Spans, func(i, j int) bool { return a.Lanes[l].Spans[i][0] < a.Lanes[l].Spans[j][0] })
	}

	work := make([][]int, lanes) // lane, interval -> commits
	for l := range work {
		work[l] = make([]int, n)
	}
	crystals := make([]map[int]map[int]int, n) // interval -> lane -> type -> changes
	elsewhere := make([]map[int]int, n)        // interval -> person -> commits, for the other authors
	links := newTunnels()
	for i := range h.Commits {
		c := &h.Commits[i]
		b, person := tl.Of[i], people.Of[i]
		lane := renumber[laneOf[person][b]]
		work[lane][b]++
		if lane == othersLane {
			if elsewhere[b] == nil {
				elsewhere[b] = map[int]int{}
			}
			elsewhere[b][person]++
		}
		if crystals[b] == nil {
			crystals[b] = map[int]map[int]int{}
		}
		if crystals[b][lane] == nil {
			crystals[b][lane] = map[int]int{}
		}
		crystals[b][lane][Code] += 0 // a commit with no change still shows work
		for _, ch := range c.Changes {
			crystals[b][lane][KindOf(ch.Path)]++
		}
		links.add(c, b, person, lane, othersLane)
	}

	for b := range a.Cells {
		a.Cells[b] = cellsOf(crystals[b])
		a.Others[b] = topPeople(elsewhere[b], otherPeople)
	}
	a.Tunnels = links.choose(n)
	a.Pauses = [][4]int{}
	stop := max(float64(pauseIntervals), pauseDays*86400/float64(tl.Size))
	for l := range a.Lanes {
		lane := &a.Lanes[l]
		for b, c := range work[l] {
			if c > 0 {
				lane.Work = append(lane.Work, b, c)
			}
		}
		var pauses [][3]int
		lane.Digs, pauses = digsOf(lane.Spans, work[l], n, stop, tl.Size)
		for _, p := range pauses {
			a.Pauses = append(a.Pauses, [4]int{l, p[0], p[1], p[2]})
		}
	}
	return a
}

// commitsByPerson counts the commits of each person in each interval.
func commitsByPerson(people People, tl Timeline) []map[int]int {
	per := make([]map[int]int, len(people.Names))
	for a := range per {
		per[a] = map[int]int{}
	}
	for i, b := range tl.Of {
		per[people.Of[i]][b]++
	}
	return per
}

// stretchesOfWork cuts the work of each person in stretches, each closed after a long silence.
// When all the people can have a lane of their own, a person has one stretch.
func stretchesOfWork(per []map[int]int, n int, own bool) []*span {
	silence := max(minSilence, n/silenceShare)
	if own {
		silence = n
	}
	var spans []*span
	for person, counts := range per {
		intervals := make([]int, 0, len(counts))
		for b := range counts {
			intervals = append(intervals, b)
		}
		sort.Ints(intervals)
		var s *span
		for _, b := range intervals {
			if s == nil || b-s.last > silence {
				s = &span{person: person, first: b, lane: -1}
				spans = append(spans, s)
			}
			s.last = b
			s.commits += counts[b]
		}
	}
	for _, s := range spans {
		s.length = float64(s.last - s.first + 4)
		s.weight = float64(math.Pow(float64(s.commits), 0.8)) * float64(math.Sqrt(s.length))
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].weight > spans[j].weight })
	return spans
}

// placeSpans gives each stretch of work a lane. Stretches go from the
// largest, each in the first free lane counted from the centre, with five
// intervals free between two of them in a lane; a person goes back to their
// first lane when it is free. When there are lanes for all the people, each
// person has a lane of their own for the whole history.
//
// The highlighted person has a shaft whenever they work, also when others would have come first:
// their stretches are placed before the others, and the others go round them.
func placeSpans(spans []*span, lanes, n int, own bool, highlight int) {
	if highlight >= 0 && !own {
		sort.SliceStable(spans, func(i, j int) bool { return spans[i].person == highlight && spans[j].person != highlight })
	}
	order := centreOut(lanes)
	taken := make([][]*span, lanes)
	home := map[int]int{}
	for i, s := range spans {
		if s.commits < smallSpan && !own && s.person != highlight {
			continue // its commits go to the other authors
		}
		s.from, s.to = shaftOf(s, n)
		if own {
			s.lane, s.placed = order[i], true
			continue
		}
		try := order
		if l, ok := home[s.person]; ok {
			try = append([]int{l}, order...)
		}
		for _, l := range try {
			if !fits(taken[l], s) {
				continue
			}
			s.lane, s.placed = l, true
			taken[l] = append(taken[l], s)
			if _, ok := home[s.person]; !ok {
				home[s.person] = l
			}
			break
		}
	}
}

// shaftOf gives the first and the last interval of the shaft of a stretch of
// work: a little after the last commit, and not shorter than 12 intervals.
func shaftOf(s *span, n int) (from, to int) {
	to = min(n-1, max(s.last+spanTail, s.first+minSpan-1))
	from = max(0, min(s.first, to-minSpan+1))
	return from, to
}

// fits tells whether a stretch can go in a lane, with the gap kept free.
func fits(lane []*span, s *span) bool {
	for _, o := range lane {
		if s.to+spanGap >= o.from && s.from <= o.to+spanGap {
			return false
		}
	}
	return true
}

// centreOut lists the lanes from the middle one outwards: 6, 5, 7, 4, 8 ...
func centreOut(lanes int) []int {
	order := make([]int, lanes)
	for d := range order {
		if d%2 == 1 {
			order[d] = lanes/2 - (d+1)/2
		} else {
			order[d] = lanes/2 + (d+1)/2
		}
	}
	return order
}

// cellsOf turns the crystals of one interval into the cells of the data, in lane order.
func cellsOf(byLane map[int]map[int]int) [][]int {
	lanes := make([]int, 0, len(byLane))
	for l := range byLane {
		lanes = append(lanes, l)
	}
	sort.Ints(lanes)
	cells := make([][]int, 0, len(lanes))
	for _, l := range lanes {
		kinds := make([]int, 0, len(byLane[l]))
		total := 0
		for k, c := range byLane[l] {
			kinds = append(kinds, k)
			total += c
		}
		sort.Slice(kinds, func(i, j int) bool {
			if byLane[l][kinds[i]] != byLane[l][kinds[j]] {
				return byLane[l][kinds[i]] > byLane[l][kinds[j]]
			}
			return kinds[i] < kinds[j]
		})
		cell := []int{l, max(1, total)}
		for _, k := range kinds[:min(topKinds, len(kinds))] {
			cell = append(cell, k, max(1, byLane[l][k]))
		}
		cells = append(cells, cell)
	}
	return cells
}

// topPeople lists the people with the most commits, at most limit.
func topPeople(commits map[int]int, limit int) []int {
	people := make([]int, 0, len(commits))
	for p := range commits {
		people = append(people, p)
	}
	sort.Slice(people, func(i, j int) bool {
		if commits[people[i]] != commits[people[j]] {
			return commits[people[i]] > commits[people[j]]
		}
		return people[i] < people[j]
	})
	return people[:min(limit, len(people))]
}

// digsOf finds where a shaft is open. A dig stops three intervals after the
// last commit before a pause, and goes on from the interval before the next
// commit: between the two is solid rock. It returns the open ranges, as pairs
// of first and last interval, and the pauses that fall inside one span:
// first interval, interval after the last, and days with no commit. The
// quiet after the last commit of a shaft stops the dig, but is not a pause.
func digsOf(spans [][4]int, work []int, n int, stop float64, size uint64) (digs []int, pauses [][3]int) {
	open := make([]bool, n)
	for _, s := range spans {
		for b := s[0]; b <= s[1]; b++ {
			open[b] = true
		}
	}
	last := -1
	for b := 0; b <= n; b++ {
		if b < n && work[b] == 0 {
			continue
		}
		if last >= 0 && float64(b-last) > stop {
			from, to := last+pauseKeep, n
			if b < n {
				to = b - 1
			}
			for x := from; x < to; x++ {
				open[x] = false
			}
			if b < n && spanHolds(spans, last, b) {
				days := int(math.Round(float64(b-last) * float64(size) / 86400))
				pauses = append(pauses, [3]int{from, to, days})
			}
		}
		last = b
	}
	for b := 0; b < n; b++ {
		if !open[b] {
			continue
		}
		e := b
		for e+1 < n && open[e+1] {
			e++
		}
		digs = append(digs, b, e)
		b = e
	}
	return digs, pauses
}

// spanHolds tells whether one span holds both intervals.
func spanHolds(spans [][4]int, a, b int) bool {
	for _, s := range spans {
		if a >= s[0] && a <= s[1] {
			return s[1] >= b
		}
	}
	return false
}

// tunnels finds shafts whose people change the same files within two intervals.
type tunnels struct {
	last  map[string]touch
	pairs map[[3]int]int // interval, lane, lane -> files in common
}

type touch struct{ person, interval, lane int }

func newTunnels() *tunnels {
	return &tunnels{last: map[string]touch{}, pairs: map[[3]int]int{}}
}

// add looks at the files of a commit. A commit that changes more than 25
// files is a mass edit and is left out. The shaft of the other authors is
// joined to nothing.
func (t *tunnels) add(c *history.Commit, interval, person, lane, othersLane int) {
	if len(c.Changes) > tunnelBigCommit {
		return
	}
	for _, ch := range c.Changes {
		if o, ok := t.last[ch.Path]; ok && o.person != person && interval-o.interval <= tunnelReach &&
			o.lane != lane && o.lane != othersLane && lane != othersLane {
			t.pairs[[3]int{interval, min(lane, o.lane), max(lane, o.lane)}]++
		}
		t.last[ch.Path] = touch{person, interval, lane}
	}
}

// choose picks at most one tunnel in each window of intervals: the pair of
// lanes with the most files in common, near ones first, with at least three.
func (t *tunnels) choose(n int) [][4]int {
	keys := make([][3]int, 0, len(t.pairs))
	for k := range t.pairs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		for x := range keys[i] {
			if keys[i][x] != keys[j][x] {
				return keys[i][x] < keys[j][x]
			}
		}
		return false
	})
	out := [][4]int{}
	for start := 0; start < n; start += tunnelWindow {
		type found struct{ total, best, at int }
		pairs := map[[2]int]*found{}
		var order [][2]int
		for _, k := range keys {
			if k[0] < start || k[0] >= start+tunnelWindow {
				continue
			}
			q := [2]int{k[1], k[2]}
			f := pairs[q]
			if f == nil {
				f = &found{at: k[0]}
				pairs[q] = f
				order = append(order, q)
			}
			f.total += t.pairs[k]
			if t.pairs[k] > f.best {
				f.best, f.at = t.pairs[k], k[0]
			}
		}
		var bestPair [2]int
		bestScore := 0
		for _, q := range order {
			f := pairs[q]
			score := f.total*4 - (q[1] - q[0]) // near lanes first
			nearer := score == bestScore && (q[0] < bestPair[0] || q[0] == bestPair[0] && q[1] < bestPair[1])
			if f.total >= tunnelMin && (score > bestScore || bestScore > 0 && nearer) {
				bestPair, bestScore = q, score
			}
		}
		if bestScore > 0 {
			out = append(out, [4]int{pairs[bestPair].at, bestPair[0], bestPair[1], pairs[bestPair].total})
		}
	}
	return out
}

// captionOf shortens a subject to what fits the caption.
func captionOf(subject string) string {
	s := strings.Join(strings.Fields(cleanText(subject)), " ")
	if r := []rune(s); len(r) > captionRunes {
		return string(r[:captionRunes-1]) + "…"
	}
	return s
}
