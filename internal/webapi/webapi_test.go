package webapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

func sample(t *testing.T, gz bool) (*history.History, []byte) {
	t.Helper()
	r := testrepo.New(t)
	for i := 0; i < 6; i++ {
		for j := 0; j < 5; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Author("Grace Hopper")
	r.Write("doc/readme.md", "r")
	r.Commit("docs")
	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := histfile.Encode(&buf, h, histfile.Meta{Name: "demo", URL: "https://example.org/o/demo"}, gz); err != nil {
		t.Fatal(err)
	}
	return h, buf.Bytes()
}

func buffers(p *Player) (runes, fg, bg []byte) {
	nr, nc := p.CellBytes()
	return make([]byte, nr), make([]byte, nc), make([]byte, nc)
}

func TestLoadGivesTheNumbers(t *testing.T) {
	for _, gz := range []bool{false, true} {
		h, data := sample(t, gz)
		p, info, err := Load(data, 10, 12)
		if err != nil || p == nil {
			t.Fatalf("gz=%v: %v", gz, err)
		}
		if info.Name != "demo" || info.URL != "https://example.org/o/demo" || info.Commits != len(h.Commits) ||
			info.Authors != 2 || info.Files != len(h.Files()) || info.Frames != 120 || info.FPS != 12 || info.Steps <= 120 {
			t.Errorf("gz=%v: info %+v", gz, info)
		}
	}
}

func TestDefaults(t *testing.T) {
	_, data := sample(t, false)
	_, info, err := Load(data, 0, 0)
	if err != nil || info.Frames != 720 || info.FPS != 12 {
		t.Errorf("%+v, %v", info, err)
	}
}

func TestLoadRefusals(t *testing.T) {
	_, data := sample(t, false)
	for name, c := range map[string]struct {
		data []byte
		dur  float64
		fps  int
		want string
	}{
		"fps too big":       {data, 10, 61, "fps"},
		"fps negative":      {data, 10, -1, "fps"},
		"duration negative": {data, -3, 12, "duration"},
		"duration huge":     {data, 100000, 12, "duration"},
		"garbage":           {[]byte("hello"), 10, 12, "history file"},
		"empty":             {nil, 10, 12, "history file"},
		"truncated":         {data[:len(data)/2], 10, 12, "history file"},
	} {
		_, _, err := Load(c.data, c.dur, c.fps)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSetSizeLimits(t *testing.T) {
	_, data := sample(t, false)
	p, _, err := Load(data, 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range [][2]int{{0, 10}, {10, 0}, {-1, 5}, {MaxCols + 1, 5}, {5, MaxRows + 1}} {
		if err := p.SetSize(s[0], s[1]); err == nil {
			t.Errorf("%v accepted", s)
		}
	}
	if err := p.SetSize(MaxCols, MaxRows); err != nil {
		t.Errorf("the largest size: %v", err)
	}
}

// What the page gets is the picture the terminal draws, cell by cell.
func TestRenderEqualsTheTerminalPicture(t *testing.T) {
	h, data := sample(t, true)
	for _, size := range [][2]int{{120, 40}, {80, 24}, {200, 60}} {
		p, info, err := Load(data, 10, 12)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.SetSize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		runes, fg, bg := buffers(p)
		for _, step := range []int{1, 40, 41, 119, 120, info.Steps} {
			cols, rows, err := p.Render(step, runes, fg, bg)
			if err != nil || cols != size[0] || rows != size[1] {
				t.Fatalf("%v step %d: %dx%d, %v", size, step, cols, rows, err)
			}
			// The terminal's way, as `repolapse snapshot` does it.
			city := replay.Build(h, "demo", 120, 12)
			city.SetLayout(skyline.NewLayout(size[0], size[1]))
			for f := 1; f <= step; f++ {
				city.Update(f)
			}
			g := city.Render(step)
			for i, c := range g.Cells {
				if got := rune(binary.LittleEndian.Uint32(runes[4*i:])); got != c.Rune {
					t.Fatalf("%v step %d cell %d: rune %q, want %q", size, step, i, got, c.Rune)
				}
				if fg[3*i] != c.FG.R || fg[3*i+1] != c.FG.G || fg[3*i+2] != c.FG.B ||
					bg[3*i] != c.BG.R || bg[3*i+1] != c.BG.G || bg[3*i+2] != c.BG.B {
					t.Fatalf("%v step %d cell %d: colours differ", size, step, i)
				}
			}
		}
	}
}

func TestRenderErrors(t *testing.T) {
	_, data := sample(t, false)
	p, _, _ := Load(data, 10, 12)
	if _, _, err := p.Render(1, make([]byte, 10), make([]byte, 10), make([]byte, 10)); err == nil {
		t.Errorf("small buffers accepted")
	}
	// A step outside the range is moved into it, not an error.
	runes, fg, bg := buffers(p)
	if _, _, err := p.Render(-4, runes, fg, bg); err != nil {
		t.Errorf("step -4: %v", err)
	}
	if _, _, err := p.Render(1<<30, runes, fg, bg); err != nil {
		t.Errorf("a huge step: %v", err)
	}
}

func TestSummary(t *testing.T) {
	_, data := sample(t, false)
	p, info, _ := Load(data, 10, 12)
	runes, fg, bg := buffers(p)
	if _, _, err := p.Render(info.Steps, runes, fg, bg); err != nil {
		t.Fatal(err)
	}
	if s := p.Summary(); !strings.HasPrefix(s, "demo: 7 commits, 2 authors, 31 files in ") {
		t.Errorf("summary %q", s)
	}
}

// Resizing in the middle keeps the replay where it is.
func TestResizeInTheMiddle(t *testing.T) {
	_, data := sample(t, false)
	p, _, _ := Load(data, 10, 12)
	runes, fg, bg := buffers(p)
	if _, _, err := p.Render(50, runes, fg, bg); err != nil {
		t.Fatal(err)
	}
	if err := p.SetSize(90, 30); err != nil {
		t.Fatal(err)
	}
	runes, fg, bg = buffers(p)
	if cols, rows, err := p.Render(51, runes, fg, bg); err != nil || cols != 90 || rows != 30 {
		t.Errorf("%dx%d, %v", cols, rows, err)
	}
}
