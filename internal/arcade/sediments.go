package arcade

import (
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// The rules of the sediments view.
const (
	// groupCount is the number of groups of folders the files are put in, one shaft each.
	groupCount = 14
	// maxBlocks is the most files the view holds at one time: with more, one
	// block stands for several files.
	maxBlocks = 2600

	// busyWeight, busyStep and quietWeight give how long an interval lasts in
	// the view: one with changes weighs 1 + 0.3 × log2(1 + changes/2), one with
	// commits but no change 0.5.
	busyStep    = 0.3
	quietWeight = 0.5
	// emptyShare is the weight of all the intervals with no commit, as a part
	// of the weight of the others: 0.4 of it is 28.6% of the whole at most, which leaves
	// room for the rounding of the weights.
	emptyShare = 0.4
	// emptyMax is the most weight one empty interval has.
	emptyMax = 0.45
	// weightScale turns the weights to whole numbers for the data.
	weightScale = 10000
)

// Sediments is the data of the sediments view.
type Sediments struct {
	// Groups are the names of the shafts, as the page shows them.
	Groups []string `json:"groups"`
	// Paths are the files that are blocks, and Group the group of each.
	Paths []string `json:"paths"`
	Group []int    `json:"group"`
	// Initial are the files, as indexes of Paths, that exist before the first commit.
	Initial []int `json:"initial"`
	// Each is the number of files a block stands for: 1 up to 2,600 files at one time.
	Each int `json:"each"`
	// Peak is the most files there are at one time.
	Peak int `json:"peak"`
	// Changes holds, for each interval, the last change of each file that changed, as
	// pairs of file and person. A deleted file is written as -file-1.
	Changes [][]int `json:"changes"`
	// Weights give how long each interval lasts in the view, as whole numbers
	// that are relative to each other.
	Weights []int `json:"weights"`
	// Candidates are the words that can be fired with the changes, the best first. The page chooses
	// among them, by the length that is on show.
	Candidates []Keyword `json:"candidates"`
}

// buildSediments makes the data of the sediments view.
func buildSediments(h *history.History, tl Timeline, people People) (Sediments, map[string]int) {
	p := plan.Build(h, groupCount)
	live := map[string]bool{}
	for _, f := range h.Initial {
		live[f] = true
	}
	peak := len(live)
	for i := range h.Commits {
		for _, c := range h.Commits[i].Changes {
			if c.Status == 'D' {
				delete(live, c.Path)
			} else {
				live[c.Path] = true
			}
		}
		peak = max(peak, len(live))
	}
	each := max(1, (peak+maxBlocks-1)/maxBlocks)

	s := Sediments{Each: each, Peak: peak, Changes: make([][]int, tl.Count), Initial: []int{}}
	for _, name := range p.Names {
		s.Groups = append(s.Groups, groupLabel(name))
	}
	ids := map[string]int{}
	groupOf := map[string]int{} // the group of each file that is a block
	idOf := func(path string) int {
		if id, ok := ids[path]; ok {
			return id
		}
		ids[path] = len(s.Paths)
		s.Paths = append(s.Paths, cleanText(path))
		s.Group = append(s.Group, p.Lookup(path))
		groupOf[path] = s.Group[len(s.Group)-1]
		return ids[path]
	}
	for _, f := range h.Initial {
		if keeps(f, each) {
			s.Initial = append(s.Initial, idOf(f))
		}
	}

	// The last change of each file in each interval: the person, or -1 - person when it was deleted.
	last := make([]map[int]int, tl.Count)
	for i := range h.Commits {
		b, person := tl.Of[i], people.Of[i]
		for _, c := range h.Commits[i].Changes {
			if !keeps(c.Path, each) {
				continue
			}
			if last[b] == nil {
				last[b] = map[int]int{}
			}
			id := idOf(c.Path)
			if c.Status == 'D' {
				last[b][id] = -1 - person
			} else {
				last[b][id] = person
			}
		}
	}
	for b := range s.Changes {
		files := make([]int, 0, len(last[b]))
		for id := range last[b] {
			files = append(files, id)
		}
		sort.Ints(files)
		list := make([]int, 0, 2*len(files))
		for _, id := range files {
			if v := last[b][id]; v < 0 {
				list = append(list, -id-1, -1-v)
			} else {
				list = append(list, id, v)
			}
		}
		s.Changes[b] = list
	}
	s.Weights = intervalWeights(s.Changes, tl)
	return s, groupOf
}

// keeps tells whether a file is a block when one block stands for each files.
// It depends on the path alone, FNV-1a on 32 bits, so the choice is the same
// whatever the order of the history.
func keeps(path string, each int) bool {
	if each == 1 {
		return true
	}
	hash := uint32(2166136261)
	for i := 0; i < len(path); i++ {
		hash = (hash ^ uint32(path[i])) * 16777619
	}
	return hash%uint32(each) == 0
}

// intervalWeights says how long each interval lasts in the sediments view
// compared to the others. An interval with changes takes longer the more it
// holds; one with commits and no change is quick; the ones with no commit at
// all share a small part, so that all of them together take at most 30% of
// the length.
func intervalWeights(changes [][]int, tl Timeline) []int {
	commits := make([]int, tl.Count)
	for _, b := range tl.Of {
		commits[b]++
	}
	weights := make([]float64, tl.Count)
	total, empty := 0.0, 0
	for b := range weights {
		switch n := len(changes[b]) / 2; {
		case n > 0:
			weights[b] = 1 + busyStep*float64(math.Log2(1+float64(n)/2))
		case commits[b] > 0:
			weights[b] = quietWeight
		default:
			empty++
		}
		total += weights[b]
	}
	if empty > 0 {
		share := min(emptyMax, total*emptyShare/float64(empty))
		for b := range weights {
			if weights[b] == 0 {
				weights[b] = share
			}
		}
	}
	out := make([]int, len(weights))
	for b, w := range weights {
		out[b] = max(1, int(math.Round(w*weightScale)))
	}
	return out
}

var (
	otherGroup = regexp.MustCompile(`^\(other\)$`)
	// folders of languages and of fixed use, which say nothing without their parent.
	bareFolder = regexp.MustCompile(`^(spanish|english|arabic|chinese|portuguese|russian|test|include|images)$`)
)

// groupLabel shortens the name of a group of folders for a shaft: the last
// folder, with the one before it when that says nothing alone.
func groupLabel(name string) string {
	name = strings.ReplaceAll(name, "(root files)", "root")
	name = strings.TrimSuffix(name, "/*")
	switch name {
	case "(other)":
		return "other"
	case "suburbs":
		return "suburbs"
	}
	parts := strings.Split(name, "/")
	label := parts[len(parts)-1]
	parts = parts[:len(parts)-1]
	if otherGroup.MatchString(label) && len(parts) > 0 {
		label = parts[len(parts)-1] + " +"
		parts = parts[:len(parts)-1]
	}
	if strings.HasPrefix(label, "[") && strings.HasSuffix(label, "]") {
		label = strings.Replace(label[1:len(label)-1], "..", "…", 1)
	}
	if len(parts) > 0 && bareFolder.MatchString(label) {
		label = parts[len(parts)-1] + "/" + label
	}
	return cleanText(label)
}
