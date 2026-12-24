package replay

import (
	"strings"
	"testing"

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
		r := New(h, "demo", 60, 12)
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
