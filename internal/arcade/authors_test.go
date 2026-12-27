package arcade

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
)

// build makes the data of the commits, with the two commits that fix the intervals at two days.
func build(t *testing.T, commits ...history.Commit) *Data {
	t.Helper()
	first, last := ends(len(commits) + 2)
	all := append([]history.Commit{first}, commits...)
	all = append(all, last)
	h := &history.History{Commits: all}
	d, err := Build(h, "test", autoLength)
	if err != nil {
		t.Fatal(err)
	}
	if d.Size != everyTwoDays || len(d.Counts) != wantedIntervals(len(all)) {
		t.Fatalf("intervals of %d s, %d of them: the history does not have the shape the tests need", d.Size, len(d.Counts))
	}
	checkData(t, h, d)
	return d
}

// laneOf finds the lane of a person at an interval, or -1.
func laneOf(d *Data, name string, interval int) int {
	for l, lane := range d.Authors.Lanes {
		for _, s := range lane.Spans {
			if s[2] >= 0 && d.People[s[2]] == name && interval >= s[0] && interval <= s[1] {
				return l
			}
		}
	}
	return -1
}

func TestAPauseStopsTheDig(t *testing.T) {
	// Ada works at intervals 0 to 2, stops for 38 intervals (76 days) and goes on.
	d := build(t, atInterval("Ada", 1), atInterval("Ada", 2), atInterval("Ada", 40), atInterval("Ada", 41),
		atInterval("Ada", 44)) // a short stop of 3 intervals: no pause
	lane := laneOf(d, "Ada", 1)
	if lane < 0 {
		t.Fatal("Ada has no shaft")
	}
	// The commits are at 1, 2, 40, 41 and 44: the dig stops 3 intervals after the second, at 5,
	// and goes on from the interval before the next commit, 39.
	var mine [][4]int
	for _, p := range d.Authors.Pauses {
		if p[0] == lane {
			mine = append(mine, p)
		}
	}
	if want := [][4]int{{lane, 5, 39, 76}}; !reflect.DeepEqual(mine, want) {
		t.Errorf("pauses of Ada %v, want %v", mine, want)
	}
	digs := d.Authors.Lanes[lane].Digs
	if len(digs) < 4 || digs[0] != 1 || digs[1] != 4 || digs[2] != 39 {
		t.Errorf("digs %v: want [1 4 39 ...]", digs)
	}
	for _, p := range d.Authors.Pauses {
		if p[2]-p[1] < 10 {
			t.Errorf("pause %v is shorter than 10 intervals", p)
		}
	}
}

func TestAPauseNeedsMoreThanFourteenDaysAndTenIntervals(t *testing.T) {
	// Intervals of two days: 14 days are 7 intervals, so 10 intervals are the limit.
	short := build(t, atInterval("Ada", 10), atInterval("Ada", 20)) // 10 intervals apart: not more than 10
	long := build(t, atInterval("Ada", 10), atInterval("Ada", 21))  // 11 apart
	count := func(d *Data) (n int) {
		for _, p := range d.Authors.Pauses {
			if p[1] >= 10 && p[2] <= 21 {
				n++
			}
		}
		return n
	}
	if count(short) != 0 || count(long) != 1 {
		t.Errorf("pauses between 10 and 21: %d and %d, want 0 and 1", count(short), count(long))
	}
}

func TestAShaftIsSharedWhenThereAreMorePeopleThanLanes(t *testing.T) {
	// 20 people, each with 8 commits in a stretch of their own, one after the other.
	var commits []history.Commit
	for person := 0; person < 20; person++ {
		for k := 0; k < 8; k++ {
			commits = append(commits, atInterval(fmt.Sprintf("Person %02d", person), person*11+k))
		}
	}
	d := build(t, commits...)
	if len(d.Authors.Lanes) > maxLanes {
		t.Errorf("%d lanes, no other authors were expected: everyone works for a while", len(d.Authors.Lanes))
	}
	if d.Authors.Shown != 20 || d.Authors.People != 21 {
		t.Errorf("%d people, %d with a shaft", d.Authors.People, d.Authors.Shown)
	}
	for l, lane := range d.Authors.Lanes {
		if len(lane.Spans) == 0 {
			t.Errorf("lane %d is empty", l)
		}
	}
	shared := false
	for _, lane := range d.Authors.Lanes {
		shared = shared || len(lane.Spans) > 1
	}
	if !shared {
		t.Error("with 20 people and 13 lanes some lane should serve two people")
	}
}

func TestAtMostThirteenPeopleWorkTogetherAndTheRestShareOneShaft(t *testing.T) {
	var commits []history.Commit
	for person := 0; person < 20; person++ { // all of them, all the time
		for k := 0; k < 10; k++ {
			commits = append(commits, atInterval(fmt.Sprintf("Person %02d", person), 20+k*5+person%5))
		}
	}
	d := build(t, commits...)
	if len(d.Authors.Lanes) != maxLanes+1 {
		t.Fatalf("%d lanes, want 13 and the other authors", len(d.Authors.Lanes))
	}
	others := d.Authors.Lanes[len(d.Authors.Lanes)-1]
	if len(others.Spans) != 1 || others.Spans[0][2] != -1 || others.Spans[0][0] != 0 || others.Spans[0][1] != len(d.Counts)-1 {
		t.Errorf("shaft of the other authors: %v", others.Spans)
	}
	if d.Authors.Shown != 13 {
		t.Errorf("%d people with a shaft, want 13", d.Authors.Shown)
	}
	listed := 0
	for _, people := range d.Authors.Others {
		listed += len(people)
		if len(people) > otherPeople {
			t.Errorf("%d people named for the other authors", len(people))
		}
	}
	if listed == 0 {
		t.Error("nobody is named for the other authors")
	}
}

func TestFewPeopleHaveALaneEachForTheWholeHistory(t *testing.T) {
	var commits []history.Commit
	// Eight people who never work together: they would fit in one lane, and have one each.
	for person := 0; person < 8; person++ {
		for k := 0; k < 5; k++ {
			commits = append(commits, atInterval(fmt.Sprintf("Person %d", person), person*25+k))
		}
	}
	d := build(t, commits...)
	if len(d.Authors.Lanes) != 9 { // the eight and Zed Zero, who ends the history
		t.Errorf("%d lanes, want 9", len(d.Authors.Lanes))
	}
	for l, lane := range d.Authors.Lanes {
		if len(lane.Spans) != 1 {
			t.Errorf("lane %d holds %d people", l, len(lane.Spans))
		}
	}
	if d.Authors.Shown != 9 {
		t.Errorf("%d people with a shaft, want 9", d.Authors.Shown)
	}
}

func TestTheBusiestPersonIsInTheMiddle(t *testing.T) {
	var commits []history.Commit
	for k := 0; k < 30; k++ {
		commits = append(commits, atInterval("Busy", 5+k))
	}
	commits = append(commits, atInterval("Quiet", 100), atInterval("Quiet", 101))
	d := build(t, commits...)
	if got, want := laneOf(d, "Busy", 10), len(d.Authors.Lanes)/2; got != want {
		t.Errorf("the busiest person is in lane %d of %d, want the middle one, %d", got, len(d.Authors.Lanes), want)
	}
}

func TestPeopleOfOneNameAreOnePersonInTheShafts(t *testing.T) {
	d := build(t, atInterval("Ada Byron", 10), atInterval("ada byron", 11), atInterval("Ada Q. Byron", 12), atInterval("Ada Byron", 13))
	n := 0
	for _, name := range d.People {
		if len(name) >= 3 && name[:3] == "Ada" || name == "ada byron" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d people called Ada in %q", n, d.People)
	}
}

func TestTunnelsJoinPeopleWhoChangeTheSameFiles(t *testing.T) {
	together := func(gap int) *Data {
		return build(t,
			atInterval("Ada", 10, modified("x/1.go", "x/2.go", "x/3.go")...),
			atInterval("Bo", 10+gap, modified("x/1.go", "x/2.go", "x/3.go")...),
			atInterval("Ada", 12), atInterval("Bo", 13))
	}
	d := together(1)
	if len(d.Authors.Tunnels) != 1 {
		t.Fatalf("tunnels %v, want one", d.Authors.Tunnels)
	}
	tunnel := d.Authors.Tunnels[0]
	ada, bo := laneOf(d, "Ada", 10), laneOf(d, "Bo", 11)
	if tunnel[1] != min(ada, bo) || tunnel[2] != max(ada, bo) || tunnel[3] != 3 || tunnel[0] != 11 {
		t.Errorf("tunnel %v, want lanes %d and %d, 3 files, at interval 11", tunnel, ada, bo)
	}
	if got := together(5).Authors.Tunnels; len(got) != 0 {
		t.Errorf("changes five intervals apart gave tunnels %v", got)
	}
	// Two files in common are not enough, and the same person does not join their own shaft.
	few := build(t, atInterval("Ada", 10, modified("x/1.go", "x/2.go")...), atInterval("Bo", 11, modified("x/1.go", "x/2.go")...),
		atInterval("Ada", 12), atInterval("Bo", 13))
	self := build(t, atInterval("Ada", 10, modified("x/1.go", "x/2.go", "x/3.go")...), atInterval("Ada", 11, modified("x/1.go", "x/2.go", "x/3.go")...),
		atInterval("Bo", 12), atInterval("Bo", 13))
	if len(few.Authors.Tunnels)+len(self.Authors.Tunnels) != 0 {
		t.Errorf("tunnels %v and %v, want none", few.Authors.Tunnels, self.Authors.Tunnels)
	}
}

func TestAMassEditJoinsNothing(t *testing.T) {
	var many []string
	for k := 0; k < 30; k++ {
		many = append(many, fmt.Sprintf("bulk/%d.go", k))
	}
	d := build(t, atInterval("Ada", 10, modified(many...)...), atInterval("Bo", 11, modified(many...)...),
		atInterval("Ada", 12), atInterval("Bo", 13))
	if len(d.Authors.Tunnels) != 0 {
		t.Errorf("tunnels %v for 30 files changed together", d.Authors.Tunnels)
	}
}

func TestCrystalsHaveTheTypeOfTheFile(t *testing.T) {
	d := build(t, atInterval("Ada", 10, modified("src/a.go", "src/b.go", "src/a_test.go", "README.md", "logo.png")...))
	lane := laneOf(d, "Ada", 10)
	var cell []int
	for _, c := range d.Authors.Cells[10] {
		if c[0] == lane {
			cell = c
		}
	}
	// 5 changes: two of code, then one of each of the others, ordered by number and by type.
	if want := []int{lane, 5, Code, 2, Tests, 1, Documents, 1}; !reflect.DeepEqual(cell, want) {
		t.Errorf("cell %v, want %v", cell, want)
	}
}

func TestACommitWithNoChangeStillShowsWork(t *testing.T) {
	d := build(t, atInterval("Ada", 10))
	lane := laneOf(d, "Ada", 10)
	if cells := d.Authors.Cells[10]; len(cells) != 1 || cells[0][0] != lane || cells[0][1] != 1 {
		t.Errorf("cells %v", cells)
	}
}
