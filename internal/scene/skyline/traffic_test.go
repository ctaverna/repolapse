package skyline

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

// trafficCity replays the given commits, one per frame.
func trafficCity(commits []history.Commit) *City {
	h := &history.History{Commits: commits}
	return New(plan.Build(h, 0), h, oneFramePerCommit(len(commits)), 12)
}

func commitWith(author string, status byte, n int) history.Commit {
	cm := history.Commit{Author: author, Date: "2005-06-15", Hour: 12}
	for i := 0; i < n; i++ {
		cm.Changes = append(cm.Changes, history.Change{Status: status, Path: fmt.Sprintf("d/f%d.go", i)})
	}
	return cm
}

func TestNoVehiclesBeforeTheFirstCommit(t *testing.T) {
	c := trafficCity([]history.Commit{commitWith("a", 'A', 1)})
	if c.Vehicles() != 0 {
		t.Errorf("%d vehicles before any commit", c.Vehicles())
	}
	row := c.Render(0).Lines()[c.layout.Ground]
	if strings.ContainsAny(row, "▄▗▖▟▙") {
		t.Errorf("something drives on an empty street: %q", row)
	}
}

func TestACommitSendsOneVehicleInTheColourOfItsAuthor(t *testing.T) {
	c := trafficCity([]history.Commit{commitWith("Ada", 'A', 1), commitWith("Bob", 'A', 1)})
	c.Update(1)
	if c.Vehicles() != 1 {
		t.Fatalf("%d vehicles after one commit", c.Vehicles())
	}
	if got, want := c.traffic[0].color, c.Color("Ada"); got != want {
		t.Errorf("colour %v, want the author's %v", got, want)
	}
}

func TestBigCommitsAreTrucksAndDirectionFollowsAddsAndDeletes(t *testing.T) {
	cases := []struct {
		cm    history.Commit
		dir   int
		truck bool
	}{
		{commitWith("a", 'A', 1), 1, false},
		{commitWith("a", 'D', 1), -1, false},
		{commitWith("a", 'M', 1), -1, false},
		{commitWith("a", 'A', truckFiles), 1, true},
		{commitWith("a", 'D', truckFiles), -1, true},
	}
	for _, tc := range cases {
		c := trafficCity([]history.Commit{tc.cm})
		c.Update(1)
		if c.Vehicles() != 1 {
			t.Fatalf("%v: %d vehicles", tc.cm.Changes[0].Status, c.Vehicles())
		}
		if v := c.traffic[0]; v.dir != tc.dir || v.truck != tc.truck {
			t.Errorf("%c x%d: dir %d truck %v, want %d %v", tc.cm.Changes[0].Status, len(tc.cm.Changes), v.dir, v.truck, tc.dir, tc.truck)
		}
	}
}

func TestVehiclesNeedRoomAtTheEntrance(t *testing.T) {
	var cs []history.Commit
	for i := 0; i < 5; i++ {
		cs = append(cs, commitWith("a", 'A', 1))
	}
	c := trafficCity(cs)
	for f := 1; f <= 5; f++ {
		c.Update(f)
	}
	if c.Vehicles() != 1 {
		t.Errorf("%d vehicles entered at once, want 1 and the rest to wait", c.Vehicles())
	}
}

func TestTrafficIsCapped(t *testing.T) {
	var cs []history.Commit
	for i := 0; i < 400; i++ {
		cs = append(cs, commitWith("a", 'A', 1))
		if i%2 == 1 {
			cs[i] = commitWith("a", 'D', 1)
		}
	}
	c := trafficCity(cs)
	for f := 1; f <= len(cs); f++ {
		c.Update(f)
		if c.Vehicles() > maxVehicles {
			t.Fatalf("frame %d: %d vehicles, the cap is %d", f, c.Vehicles(), maxVehicles)
		}
	}
}

func TestVehiclesLeaveTheStreet(t *testing.T) {
	c := trafficCity([]history.Commit{commitWith("a", 'A', 1)})
	c.Update(1)
	cross := framesFor(crossSeconds, c.fps)
	for f := 2; f <= 1+cross+2; f++ {
		c.Update(f)
	}
	if c.Vehicles() != 0 {
		t.Errorf("%d vehicles still there after crossing", c.Vehicles())
	}
}

func TestVehiclesCrossTheScreenWhateverItsWidth(t *testing.T) {
	for _, w := range []int{40, 80, 200} {
		c := trafficCity([]history.Commit{commitWith("a", 'A', 1)})
		c.SetLayout(NewLayout(w, 24))
		c.Update(1)
		cross := framesFor(crossSeconds, c.fps)
		last := c.Render(1 + cross - 1).Lines()[c.layout.Lane(1)]
		// It ends near the right edge, whatever the width.
		if r := []rune(last); !strings.ContainsAny(string(r[len(r)-8:]), "▄▖▗") {
			t.Errorf("width %d: the vehicle is not near the right edge at the end: %q", w, last)
		}
	}
}

func TestEachWayHasItsOwnLane(t *testing.T) {
	l := NewLayout(100, 40)
	if l.Street != 2 || l.Lane(1) == l.Lane(-1) {
		t.Fatalf("the street has %d rows and lanes %d and %d", l.Street, l.Lane(1), l.Lane(-1))
	}
	if PlainLayout.Street != 1 || PlainLayout.Lane(1) != PlainLayout.Lane(-1) {
		t.Errorf("the plain layout has two lanes")
	}
	for dir, cm := range map[int]history.Commit{1: commitWith("a", 'A', 1), -1: commitWith("a", 'D', 1)} {
		c := trafficCity([]history.Commit{cm})
		c.SetLayout(l)
		c.Update(1)
		lines := c.Render(30).Lines()
		other := l.Lane(-dir)
		if !strings.ContainsAny(lines[l.Lane(dir)], "▄▗▖") {
			t.Errorf("dir %d: nothing in its lane %d", dir, l.Lane(dir))
		}
		if strings.ContainsAny(lines[other], "▖▗▙▟") {
			t.Errorf("dir %d: a vehicle in the other lane %d: %q", dir, other, lines[other])
		}
	}
}
