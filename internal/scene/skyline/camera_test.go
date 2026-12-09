package skyline

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plan"
)

func TestPlainLayout(t *testing.T) {
	l := PlainLayout
	if l.W != 120 || l.H != 40 {
		t.Fatalf("plain layout is %dx%d, want 120x40", l.W, l.H)
	}
	if l.MaxFloors != 22 {
		t.Errorf("MaxFloors = %d, want 22 (base 35, top 13)", l.MaxFloors)
	}
	if !l.Big || l.BoardN != 10 || l.BoardW != 30 || l.TopArea != 7 {
		t.Errorf("layout = %+v", l)
	}
}

func TestLayoutSmallScreens(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {60, 20}, {200, 60}, {40, 14}} {
		l := NewLayout(sz[0], sz[1])
		if l.MaxFloors < 2 {
			t.Errorf("%dx%d: MaxFloors = %d, want at least 2", sz[0], sz[1], l.MaxFloors)
		}
		if l.Base >= l.Ticker {
			t.Errorf("%dx%d: base row %d is not above the ticker row %d", sz[0], sz[1], l.Base, l.Ticker)
		}
	}
}

func TestNice(t *testing.T) {
	want := []int{1, 2, 3, 4, 5, 6, 8, 10, 12, 15, 20, 25, 30, 40, 50, 60, 80, 100, 120, 150}
	if got := nice[:len(want)]; !reflect.DeepEqual(got, want) {
		t.Errorf("nice starts %v, want %v", got, want)
	}
	if !sort.IntsAreSorted(nice) {
		t.Errorf("nice is not sorted")
	}
	for i := 1; i < len(nice); i++ {
		if nice[i] == nice[i-1] {
			t.Errorf("duplicate %d", nice[i])
		}
	}
}

func TestNiceAtLeast(t *testing.T) {
	cases := []struct {
		need float64
		want int
	}{
		{0.1, 1}, {1, 1}, {1.01, 2}, {7, 8}, {8, 8}, {8.5, 10}, {13, 15}, {1e12, nice[len(nice)-1]},
	}
	for _, c := range cases {
		if got := niceAtLeast(c.need); got != c.want {
			t.Errorf("niceAtLeast(%v) = %d, want %d", c.need, got, c.want)
		}
	}
}

func TestFormatScale(t *testing.T) {
	cases := map[int]string{
		100: "1", 125: "1.25", 150: "1.5", 175: "1.75", 200: "2",
		400: "4", 1000: "10", 1500: "15", 25: "0.25", 100000: "1000",
	}
	for h, want := range cases {
		if got := FormatScale(h); got != want {
			t.Errorf("FormatScale(%d) = %q, want %q", h, got, want)
		}
	}
}

// files returns n paths inside dir.
func files(dir string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s/f%04d.go", dir, i)
	}
	return out
}

// growing makes a city whose only building gains one file per commit.
func growing(n int) *City {
	var cs [][]history.Change
	for i := 0; i < n; i++ {
		cs = append(cs, add(fmt.Sprintf("src/f%04d.go", i)))
	}
	h := synth(cs...)
	return New(plan.Build(h, 0), h, oneFramePerCommit(n), 12)
}

// checkScaleContract checks what the plain output promises about the scale.
func checkScaleContract(t *testing.T, c *City, prev int) {
	t.Helper()
	s := c.Scale()
	if s < prev {
		t.Fatalf("scale went down: %d after %d", s, prev)
	}
	if float64(s) > float64(prev)*maxStep+1e-9 {
		t.Fatalf("scale grew from %d to %d, more than 25%%", prev, s)
	}
	if s < quarterLimit && s%quarterQuantum != 0 {
		t.Fatalf("scale %d is not a multiple of a quarter", s)
	}
	if s >= quarterLimit && s%wholeQuantum != 0 {
		t.Fatalf("scale %d is not a whole number", s)
	}
}

func TestScaleContractWhileGrowing(t *testing.T) {
	c := growing(600)
	prev := c.Scale()
	for f := 1; f <= 600; f++ {
		c.Update(f)
		checkScaleContract(t, c, prev)
		prev = c.Scale()
	}
	if prev == initialScale {
		t.Errorf("the camera never pulled back")
	}
}

func TestEveryBuildingFitsOnceTheCameraSettles(t *testing.T) {
	c := growing(600)
	for f := 1; f <= 600; f++ {
		c.Update(f)
	}
	// Some frames of calm, in which the camera arrives.
	for f := 601; f <= 640; f++ {
		c.Update(f)
	}
	if c.Zooming() {
		t.Fatalf("still zooming: scale %d, target %d", c.Scale(), c.ScaleTarget())
	}
	for _, b := range c.Standing() {
		if fl := c.Floors(b); fl > c.MaxFloors() {
			t.Errorf("building %q has %d floors, more than %d", b.Name, fl, c.MaxFloors())
		}
	}
}

func TestFloorsAreCeilingOfFilesOverScale(t *testing.T) {
	c := growing(300)
	for f := 1; f <= 300; f++ {
		c.Update(f)
		for _, b := range c.Standing() {
			// The same number computed with floating point, as a checker would.
			want := int(math.Ceil(float64(b.Files) / (float64(c.Scale()) / 100)))
			if got := c.Floors(b); got != want {
				t.Fatalf("frame %d: %d files at scale %s: %d floors, floating point says %d",
					f, b.Files, FormatScale(c.Scale()), got, want)
			}
		}
	}
	if got := c.Floors(&Building{}); got != 0 {
		t.Errorf("an empty building has %d floors", got)
	}
}

func TestPullBackSpansSeveralFrames(t *testing.T) {
	// 40 files, then 500 at once: the camera must not jump to the end.
	var cs [][]history.Change
	cs = append(cs, add(files("src", 40)...))
	cs = append(cs, add(files("src/big", 500)...))
	for i := 0; i < 60; i++ {
		cs = append(cs, nil)
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)

	prev := c.Scale()
	moves := 0
	for f := 1; f <= len(cs); f++ {
		c.Update(f)
		checkScaleContract(t, c, prev)
		if c.Scale() != prev {
			moves++
		}
		prev = c.Scale()
	}
	if moves < 4 {
		t.Errorf("the scale moved in %d frames, want a gradual pull-back of at least 4", moves)
	}
}

func TestZoomReporting(t *testing.T) {
	c := growing(200)
	sawZoom, sawProgress := false, false
	for f := 1; f <= 200; f++ {
		c.Update(f)
		p := c.ZoomProgress()
		if p < 0 || p > 1 {
			t.Fatalf("frame %d: progress %v out of 0..1", f, p)
		}
		if c.Zooming() {
			sawZoom = true
			if c.ZoomFrom() == 0 {
				t.Fatalf("frame %d: zooming without a start scale", f)
			}
			if p < 1 {
				sawProgress = true
			}
		}
	}
	if !sawZoom || !sawProgress {
		t.Errorf("zoom seen: %v, progress seen: %v", sawZoom, sawProgress)
	}
	// Long after, the camera forgets the pull-back.
	for f := 201; f <= 260; f++ {
		c.Update(f)
	}
	if c.Zooming() || c.ZoomFrom() != 0 || c.ZoomProgress() != 1 {
		t.Errorf("zooming %v, from %d, progress %v", c.Zooming(), c.ZoomFrom(), c.ZoomProgress())
	}
}

func TestSpikeSettlesOnARoundScale(t *testing.T) {
	// 30 files, then 581 time-zone files added and deleted the next frame.
	// Going all the way to fit them (scale 40) would be absurd.
	zone := files("zoneinfo", 581)
	var cs [][]history.Change
	cs = append(cs, add(files("src", 30)...))
	cs = append(cs, add(zone...))
	cs = append(cs, del(zone...))
	for i := 0; i < 80; i++ {
		cs = append(cs, nil)
	}
	h := synth(cs...)
	c := New(plan.Build(h, 0), h, oneFramePerCommit(len(cs)), 12)

	prev := c.Scale()
	for f := 1; f <= len(cs); f++ {
		c.Update(f)
		checkScaleContract(t, c, prev)
		prev = c.Scale()
	}
	if prev >= 1000 {
		t.Errorf("the spike pulled the camera to %s files per floor", FormatScale(prev))
	}
	if prev%100 != 0 || sort.SearchInts(nice, prev/100) == len(nice) || nice[sort.SearchInts(nice, prev/100)] != prev/100 {
		t.Errorf("the camera ended at %s, which is not a round scale", FormatScale(prev))
	}
	if c.Zooming() {
		t.Errorf("still zooming at the end")
	}
}

func TestStartingInTheMiddleFramesTheExistingCity(t *testing.T) {
	h := synth(add("src/new.go"))
	h.Initial = files("src", 300)
	c := New(plan.Build(h, 0), h, []int{1}, 12)
	c.Update(1)
	// 301 files, 22 floors, 80% fill: 301 / (22 * 0.8) = 17.1, so 20.
	if got := c.Scale(); got != 2000 {
		t.Errorf("starting scale = %s, want 20", FormatScale(got))
	}
	if c.Zooming() {
		t.Errorf("the starting frame should not be a pull-back")
	}
}

func TestNeverPullsBackWithoutNeed(t *testing.T) {
	// Twenty files fit in 22 floors at scale 1: the camera stays put.
	h := synth(add(files("src", 20)...))
	c := New(plan.Build(h, 0), h, []int{1, 1, 1}, 12)
	for f := 1; f <= 3; f++ {
		c.Update(f)
	}
	if c.Scale() != initialScale {
		t.Errorf("scale = %d, want %d", c.Scale(), initialScale)
	}
}

func TestSetMaxFloorsChangesWhatFits(t *testing.T) {
	small := growing(100)
	small.SetLayout(NewLayout(120, 20)) // 8 floors fit
	if small.MaxFloors() != 8 {
		t.Fatalf("MaxFloors = %d, want 8", small.MaxFloors())
	}
	big := growing(100)
	for f := 1; f <= 100; f++ {
		small.Update(f)
		big.Update(f)
	}
	if small.Scale() <= big.Scale() {
		t.Errorf("a shorter screen (scale %d) should pull back more than a taller one (%d)", small.Scale(), big.Scale())
	}
	small.SetLayout(NewLayout(10, 3)) // a tiny screen
	if small.MaxFloors() != 2 {
		t.Errorf("MaxFloors = %d, want at least 2", small.MaxFloors())
	}
}
