package replay

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/scene"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/scene/territory"
)

func TestParseLook(t *testing.T) {
	def := DefaultLook()
	with := func(f func(*Look)) Look {
		l := def
		f(&l)
		return l
	}
	cases := []struct {
		style, scenery, hud string
		want                Look
	}{
		{"", "", "", def},
		{"skyline", "none", "board", with(func(l *Look) { l.Scenery, l.HUD = 0, scene.Board })},
		{"treemap", "", "", with(func(l *Look) { l.Style = StyleTreemap })},
		{"treemap", "flash", "header,ticker", with(func(l *Look) {
			l.Style, l.MapScenery, l.HUD = StyleTreemap, territory.Flash, scene.Header|scene.Ticker
		})},
		{"Petri", "life,fade", "all", with(func(l *Look) {
			l.Style, l.MapScenery, l.HUD = StylePetri, territory.Life|territory.Fade, scene.AllPanels
		})},
	}
	for _, c := range cases {
		got, err := ParseLook(c.style, c.scenery, c.hud)
		if err != nil || got != c.want {
			t.Errorf("ParseLook(%q, %q, %q) = %+v, %v; want %+v", c.style, c.scenery, c.hud, got, err, c.want)
		}
	}
	// The panels are the same for every style; the scenery is each one's.
	for _, bad := range [][3]string{{"city", "", ""}, {"treemap", "trees", ""}, {"petri", "gaps", ""}, {"skyline", "life", ""}, {"petri", "", "details"}} {
		if _, err := ParseLook(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("ParseLook%q takes it", bad)
		}
	}
	if _, err := ParseLook("nope", "", ""); err == nil || !strings.Contains(err.Error(), "treemap") {
		t.Errorf("the error for an unknown style does not list the styles: %v", err)
	}
	if _, err := ParseLook("petri", "trees", ""); err == nil || !strings.Contains(err.Error(), "life") {
		t.Errorf("the error for a wrong scenery does not list the style's: %v", err)
	}
	if def.HUD != skyline.DefaultHUD {
		t.Errorf("the default panels differ from the city's")
	}
}

func TestMapStylesReplay(t *testing.T) {
	h := cityRepo(t)
	for _, style := range []string{StyleTreemap, StylePetri} {
		l, err := ParseLook(style, "", "all")
		if err != nil {
			t.Fatal(err)
		}
		r := New(h, "demo", Timing{Frames: 60}, 12)
		r.SetLook(l)
		r.SetSize(80, 24)
		if r.City() != nil {
			t.Errorf("%s: City() is not nil", style)
		}
		end := r.Grid(r.Steps()).Hash()
		// Going back and forward gives the same picture.
		r.Grid(5)
		if got := r.Grid(r.Steps()).Hash(); got != end {
			t.Errorf("%s: the last picture changes after a jump", style)
		}
		if s := Summary("demo", r.Scene()); !strings.HasSuffix(s, " territories.") {
			t.Errorf("%s: summary %q", style, s)
		}
	}
}

func highlightHistory() *history.History {
	h := &history.History{}
	for i, a := range []string{" Ada Lovelace", "Grace Hopper", "Ada Lovelace"} {
		h.Commits = append(h.Commits, history.Commit{
			Author: a, Date: "2001-01-0" + string(rune('1'+i)), Hour: 12, CTime: int64(i) * 86400,
			Changes: []history.Change{{Status: 'A', Path: "src/f" + string(rune('a'+i)) + ".go"}},
		})
	}
	return h
}

func TestLookCheck(t *testing.T) {
	h := highlightHistory()
	for name, ok := range map[string]bool{
		"": true, "Grace Hopper": true, "grace hopper": true, "  GRACE HOPPER ": true, "ada lovelace": true,
		"Grace": false, "Hopper": false, "Nobody": false, "  ": false,
	} {
		l := DefaultLook()
		l.Highlight = name
		err := l.Check(h)
		if (err == nil) != ok {
			t.Errorf("Check(%q) = %v, want ok=%v", name, err, ok)
		}
		if err != nil {
			if !errors.Is(err, ErrUnknownAuthor) || err.Error() != fmt.Sprintf("no author named %q", name) {
				t.Errorf("Check(%q) = %v", name, err)
			}
		}
	}
}

// Build gives the highlighted author their own colour and the others grey, in
// each style, and leaves an unknown name off.
func TestLookBuildHighlight(t *testing.T) {
	h := highlightHistory()
	for _, style := range Styles {
		l, err := ParseLook(style, "", "")
		if err != nil {
			t.Fatal(err)
		}
		colorOf := func(l Look, author string) cell.RGB {
			switch s := l.Build(h, "", Timing{Frames: 3}, 10).(type) {
			case *skyline.City:
				return s.Color(author)
			case *territory.Map:
				return s.Color(author)
			}
			t.Fatal("unexpected scene")
			return cell.RGB{}
		}
		l.Highlight = "grace hopper"
		plain := DefaultLook()
		plain.Style = style
		for _, a := range []string{" Ada Lovelace", "Grace Hopper"} {
			want := colorOf(plain, a)
			if a != "Grace Hopper" {
				want = skyline.Grey(want)
			}
			if got := colorOf(l, a); got != want {
				t.Errorf("%s, %q: colour %v, want %v", style, a, got, want)
			}
		}
		l.Highlight = "Nobody"
		for _, a := range []string{" Ada Lovelace", "Grace Hopper"} {
			if got, want := colorOf(l, a), colorOf(plain, a); got != want {
				t.Errorf("%s, unknown name, %q: colour %v, want %v", style, a, got, want)
			}
		}
	}
}

// Two authors whose names differ only by case are both highlighted, in each
// style, each in the colour they have without the option.
func TestLookBuildHighlightTwoSpellings(t *testing.T) {
	h := &history.History{}
	for i, a := range []string{"Victor Felder", "Victor Felder", "victor felder", "Bob", "Bob", "Bob"} {
		h.Commits = append(h.Commits, history.Commit{
			Author: a, Date: "2001-01-0" + string(rune('1'+i)), Hour: 12, CTime: int64(i) * 86400,
			Changes: []history.Change{{Status: 'A', Path: "src/f" + string(rune('a'+i)) + ".go"}},
		})
	}
	if err := (Look{Highlight: " VICTOR felder "}).Check(h); err != nil {
		t.Fatal(err)
	}
	for _, style := range Styles {
		plain, err := ParseLook(style, "", "")
		if err != nil {
			t.Fatal(err)
		}
		l := plain
		l.Highlight = " VICTOR felder "
		colorOf := func(l Look, author string) cell.RGB {
			switch s := l.Build(h, "", Timing{Frames: 6}, 10).(type) {
			case *skyline.City:
				return s.Color(author)
			case *territory.Map:
				return s.Color(author)
			}
			t.Fatal("unexpected scene")
			return cell.RGB{}
		}
		if colorOf(plain, "Victor Felder") == colorOf(plain, "victor felder") {
			t.Fatalf("%s: the two spellings have the same colour", style)
		}
		for _, a := range []string{"Victor Felder", "victor felder", "Bob"} {
			want := colorOf(plain, a)
			if a == "Bob" {
				want = skyline.Grey(want)
			}
			if got := colorOf(l, a); got != want {
				t.Errorf("%s, %q: colour %v, want %v", style, a, got, want)
			}
		}
	}
}
