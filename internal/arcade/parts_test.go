package arcade

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestParsePartsGivesTheNamesThatAreOff(t *testing.T) {
	for _, c := range []struct {
		hud, scenery string
		want         []string
	}{
		{"all", "all", []string{}},
		{"none", "none", []string{"header", "names", "words", "legend", "ticker", "map", "lights", "particles"}},
		{"header,words", "lights", []string{"names", "legend", "ticker", "map", "particles"}},
		{" Header , WORDS ", "ALL", []string{"names", "legend", "ticker", "map"}},
		{"all", "particles", []string{"lights"}},
		{"", "", []string{"header", "names", "words", "legend", "ticker", "map", "lights", "particles"}},
		{"map,map", "all", []string{"header", "names", "words", "legend", "ticker"}},
	} {
		got, err := ParseParts(c.hud, c.scenery)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseParts(%q, %q) = %v, %v; want %v", c.hud, c.scenery, got, err, c.want)
		}
	}
}

// A name that only the terminal has is unknown, and the message lists the valid ones, as the replay does.
func TestParsePartsRefusesUnknownNames(t *testing.T) {
	for _, c := range []struct{ hud, scenery, want string }{
		{"board", "all", `unknown panel "board": use all, none, header, names, words, legend, ticker, map`},
		{"calendar", "all", `unknown panel "calendar"`},
		{"summary,header", "all", `unknown panel "summary"`},
		{"all", "trees", `unknown scenery "trees": use all, none, lights, particles`},
		{"all", "sky", `unknown scenery "sky"`},
	} {
		_, err := ParseParts(c.hud, c.scenery)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("ParseParts(%q, %q) gave %v, want %q", c.hud, c.scenery, err, c.want)
		}
	}
}

func TestTheDataHoldsTheAutoLengthAndTheHiddenParts(t *testing.T) {
	h := invented()
	d, err := BuildWith(h, "demo", Options{Length: Length{Seconds: 45}, Hidden: []string{"map", "particles"}})
	if err != nil {
		t.Fatal(err)
	}
	auto, _ := Build(h, "demo", autoLength)
	if d.Seconds != 45 || d.AutoSeconds != auto.Seconds || !reflect.DeepEqual(d.Hidden, []string{"map", "particles"}) {
		t.Errorf("seconds %v, auto %v (want %v), hidden %v", d.Seconds, d.AutoSeconds, auto.Seconds, d.Hidden)
	}
	if auto.Hidden == nil || len(auto.Hidden) != 0 {
		t.Errorf("hidden %v with nothing turned off", auto.Hidden)
	}
	// The length changes the seconds, and nothing else of the data: not the authors, not the candidates.
	other, _ := Build(h, "demo", Length{Seconds: 300})
	if !reflect.DeepEqual(other.Authors, auto.Authors) || !reflect.DeepEqual(other.Sediments, auto.Sediments) || !reflect.DeepEqual(other.Counts, auto.Counts) {
		t.Error("the length changed more than the seconds")
	}
}

// The page names the parts as the command does: the two lists are written in both places.
func TestThePageNamesThePartsAsTheCommandDoes(t *testing.T) {
	text, err := readText(assets, "page/settings.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		constant string
		want     []string
	}{{"PANEL_NAMES", PanelNames}, {"SCENERY_NAMES", SceneryNames}} {
		m := regexp.MustCompile(`const ` + c.constant + ` = \[([^\]]*)\]`).FindStringSubmatch(text)
		if m == nil {
			t.Fatalf("settings.js has no %s", c.constant)
		}
		var got []string
		for _, name := range strings.Split(m[1], ",") {
			got = append(got, strings.Trim(strings.TrimSpace(name), "'"))
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: the page has %v, the command %v", c.constant, got, c.want)
		}
	}
}
