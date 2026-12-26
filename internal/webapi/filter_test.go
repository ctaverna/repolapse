package webapi

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/cell"
	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/pathfilter"
	"github.com/ctaverna/repolapse/internal/replay"
)

func encode(t *testing.T, h *history.History) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := histfile.Encode(&buf, h, histfile.Meta{Name: "demo"}, false); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func commitOf(author, path string, i int) history.Commit {
	return history.Commit{
		Hash: fmt.Sprintf("%040d", i), Short: fmt.Sprintf("%07d", i), Author: author, Date: fmt.Sprintf("2001-01-%02d", i+1),
		Hour: 12, TZ: "Z", Subject: "s", CTime: int64(i) * 86400,
		Changes: []history.Change{{Status: 'A', Path: path}},
	}
}

// grid is the picture of a step, as the page gets it.
func grid(t *testing.T, p *Player, step int) []cell.Cell {
	t.Helper()
	if err := p.SetSize(80, 24); err != nil {
		t.Fatal(err)
	}
	return append([]cell.Cell(nil), p.r.Grid(step).Cells...)
}

func equalCells(a, b []cell.Cell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The filters are the ones of the command line: the player shows the same
// history, and so the same picture, as a replay of the filtered history.
func TestLoadAppliesTheFilters(t *testing.T) {
	h, data := sample(t, false)
	for name, o := range map[string]Options{
		"only":    {Only: []string{"src"}},
		"exclude": {Exclude: []string{"doc"}},
		"both":    {Only: []string{"src/**"}, Exclude: []string{"src/m0"}},
	} {
		o.Duration, o.FPS = 10, 12
		p, info, err := LoadWith(data, o)
		if err != nil || len(info.Notices) != 0 {
			t.Fatalf("%s: %v, %+v", name, err, info.Notices)
		}
		f, err := pathfilter.Compile(o.Only, o.Exclude)
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := history.Filter(h, f.Selected)
		if err != nil {
			t.Fatal(err)
		}
		if info.Commits != len(want.Commits) || info.Files != len(want.Files()) || info.Authors != len(want.Authors()) {
			t.Errorf("%s: %d commits, %d files, %d authors; want %d, %d, %d", name,
				info.Commits, info.Files, info.Authors, len(want.Commits), len(want.Files()), len(want.Authors()))
		}
		if info.Commits >= len(h.Commits) {
			t.Errorf("%s: the filter left every commit", name)
		}
		r := replay.New(want, "demo", replay.Timing{Frames: info.Frames}, info.FPS)
		r.SetLook(replay.DefaultLook())
		r.SetSize(80, 24)
		if got := grid(t, p, 50); !equalCells(got, r.Grid(50).Cells) {
			t.Errorf("%s: the picture is not the one of the filtered history", name)
		}
	}
}

// A filter that fails is left out as a whole, with a message, and the replay
// plays the whole history; the highlight, which is another setting, stays.
func TestLoadLeavesOutAFilterThatFails(t *testing.T) {
	h, data := sample(t, false)
	// The selected files are there before the first commit and no commit
	// changes them.
	idle := &history.History{Initial: []string{"a.go", "b.go"}, Commits: []history.Commit{commitOf("Ada Lovelace", "b.go", 0)}}
	idle.Commits[0].Changes[0].Status = 'M'
	for name, c := range map[string]struct {
		data []byte
		o    Options
		want string
	}{
		"bad exclude": {data, Options{Exclude: []string{"["}}, `exclude "[": unclosed [`},
		"bad only":    {data, Options{Only: []string{"src", "a//b"}}, `only "a//b"`},
		"empty":       {data, Options{Exclude: []string{""}}, "empty pattern"},
		"no file":     {data, Options{Only: []string{"nothing"}}, "no file matches the filters"},
		"no commit":   {encode(t, idle), Options{Only: []string{"a.go"}}, "no commit changes the files the filters keep"},
		"everything":  {data, Options{Exclude: []string{"**"}}, "no file matches the filters"},
	} {
		c.o.Highlight = "ada lovelace"
		_, info, err := LoadWith(c.data, c.o)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(info.Notices) != 1 || !strings.HasPrefix(info.Notices[0], "The filters were ignored: ") || !strings.Contains(info.Notices[0], c.want) {
			t.Errorf("%s: notices %q, want one with %q", name, info.Notices, c.want)
		}
		if name != "no commit" && (info.Commits != len(h.Commits) || info.Files != len(h.Files())) {
			t.Errorf("%s: %d commits and %d files, want the whole history", name, info.Commits, info.Files)
		}
		if info.Highlight != "ada lovelace" {
			t.Errorf("%s: the highlight %q was not kept", name, info.Highlight)
		}
	}
	// The notice quotes the pattern as text: it holds no markup of its own.
	_, info, _ := LoadWith(data, Options{Exclude: []string{"<img src=x onerror=alert(1)>["}})
	if len(info.Notices) != 1 || !strings.Contains(info.Notices[0], "<img src=x onerror=alert(1)>[") {
		t.Errorf("notices %q", info.Notices)
	}
}

// The highlight is looked up in the filtered history, or in the whole one when
// the filter failed.
func TestLoadHighlight(t *testing.T) {
	_, data := sample(t, false)
	for name, c := range map[string]struct {
		o       Options
		kept    string
		notices int
	}{
		"none":                   {Options{}, "", 0},
		"any case":               {Options{Highlight: "grace HOPPER"}, "grace HOPPER", 0},
		"surrounding spaces":     {Options{Highlight: "  Grace Hopper "}, "  Grace Hopper ", 0},
		"unknown":                {Options{Highlight: "Nobody"}, "", 1},
		"part of a name":         {Options{Highlight: "Grace"}, "", 1},
		"in the filtered":        {Options{Highlight: "Grace Hopper", Only: []string{"doc"}}, "Grace Hopper", 0},
		"not in the filtered":    {Options{Highlight: "Grace Hopper", Only: []string{"src"}}, "", 1},
		"filter failed, in all":  {Options{Highlight: "Grace Hopper", Only: []string{"nothing"}}, "Grace Hopper", 1},
		"filter failed, unknown": {Options{Highlight: "Nobody", Only: []string{"nothing"}}, "", 2},
		"name too long":          {Options{Highlight: strings.Repeat("a", MaxNameLen+1)}, "", 1},
		"name of the limit":      {Options{Highlight: strings.Repeat("é", MaxNameLen)}, "", 1}, // no such author, but not too long
	} {
		p, info, err := LoadWith(data, c.o)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if info.Highlight != c.kept || len(info.Notices) != c.notices || p.r.Look().Highlight != c.kept {
			t.Errorf("%s: highlight %q (look %q), notices %q; want %q and %d", name, info.Highlight, p.r.Look().Highlight, info.Notices, c.kept, c.notices)
		}
	}
	_, info, _ := LoadWith(data, Options{Highlight: "Nobody"})
	if len(info.Notices) != 1 || info.Notices[0] != `The highlight was ignored: no author named "Nobody"` {
		t.Errorf("notices %q", info.Notices)
	}
	_, info, _ = LoadWith(data, Options{Highlight: strings.Repeat("é", MaxNameLen)})
	if len(info.Notices) != 1 || strings.Contains(info.Notices[0], "longer") {
		t.Errorf("a name of %d characters is not too long: %q", MaxNameLen, info.Notices)
	}
}

// A list over a limit is ignored with a message; the other list and the
// highlight stay. The limits count characters, not bytes.
func TestLoadLimits(t *testing.T) {
	h, data := sample(t, false)
	many := make([]string, MaxPatterns+1)
	for i := range many {
		many[i] = fmt.Sprintf("p%d", i)
	}
	ok := many[:MaxPatterns]
	long := []string{strings.Repeat("a", MaxPatternLen+1)}
	wide := []string{strings.Repeat("é", MaxPatternLen)} // 200 bytes, 100 characters
	for name, c := range map[string]struct {
		o       Options
		files   int
		notices int
	}{
		"too many":        {Options{Exclude: many}, len(h.Files()), 1},
		"at the limit":    {Options{Exclude: ok}, len(h.Files()), 0},
		"too long":        {Options{Only: long}, len(h.Files()), 1},
		"wide characters": {Options{Exclude: wide}, len(h.Files()), 0},
		"one list only":   {Options{Only: long, Exclude: []string{"doc"}}, len(h.Files()) - 1, 1},
	} {
		_, info, err := LoadWith(data, c.o)
		if err != nil || info.Files != c.files || len(info.Notices) != c.notices {
			t.Errorf("%s: %d files, notices %q, %v; want %d files and %d notices", name, info.Files, info.Notices, err, c.files, c.notices)
		}
	}
}

// The highlight goes through Configure, without reading the history again. An
// unknown name gives a message and leaves the highlight off.
func TestConfigureHighlight(t *testing.T) {
	_, data := sample(t, false)
	p, info, err := LoadWith(data, Options{Duration: 10, FPS: 12})
	if err != nil {
		t.Fatal(err)
	}
	h := p.h
	plain := grid(t, p, 50)

	steps, notice, err := p.Configure("", "all", "all", "grace hopper")
	if err != nil || notice != "" || steps < info.Steps {
		t.Fatalf("%d steps, %q, %v", steps, notice, err)
	}
	if p.r.Look().Highlight != "grace hopper" {
		t.Errorf("the highlight is %q", p.r.Look().Highlight)
	}
	if got := grid(t, p, 50); equalCells(got, plain) {
		t.Error("the highlight does not change the picture")
	}
	if p.h != h {
		t.Error("the history was read again")
	}

	// An unknown name: a message, no highlight, the other settings applied.
	steps, notice, err = p.Configure(StyleTreemap, "all", "header", "Nobody")
	if err != nil || notice != `The highlight was ignored: no author named "Nobody"` || steps < 1 {
		t.Fatalf("%d steps, %q, %v", steps, notice, err)
	}
	if got := p.r.Look(); got.Highlight != "" || got.Style != StyleTreemap {
		t.Errorf("look %+v", got)
	}
	if p.h != h {
		t.Error("the history was read again")
	}

	// Off again, and the picture is the one without it.
	if _, notice, err = p.Configure(StyleSkyline, "all", "all", ""); err != nil || notice != "" {
		t.Fatalf("%q, %v", notice, err)
	}
	if got := grid(t, p, 50); !equalCells(got, plain) {
		t.Error("with the highlight off the picture is not the plain one")
	}

	// A bad list is an error and changes nothing.
	if _, _, err := p.Configure("", "rain", "all", "grace hopper"); err == nil || p.r.Look().Highlight != "" {
		t.Errorf("a bad list: %v, highlight %q", err, p.r.Look().Highlight)
	}
}

// In Configure the name is looked up in the filtered history.
func TestConfigureHighlightInTheFilteredHistory(t *testing.T) {
	_, data := sample(t, false)
	p, _, err := LoadWith(data, Options{Only: []string{"src"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, notice, err := p.Configure("", "all", "all", "Grace Hopper"); err != nil || notice == "" {
		t.Errorf("Grace Hopper has no commit left: %q, %v", notice, err)
	}
	if _, notice, err := p.Configure("", "all", "all", "Ada Lovelace"); err != nil || notice != "" {
		t.Errorf("%q, %v", notice, err)
	}
}

// Names and patterns with spaces and letters outside ASCII work, as they come
// out of a percent-encoded address.
func TestNonASCIINamesAndPatterns(t *testing.T) {
	h := &history.History{Commits: []history.Commit{
		commitOf("Zoë Ünal", "docs/Über uns/ça va.md", 0),
		commitOf("Bob", "src/main.go", 1),
		commitOf("Bob", "src/util.go", 2),
	}}
	data := encode(t, h)
	_, info, err := LoadWith(data, Options{Only: []string{"Über uns"}, Highlight: "zoë ünal"})
	if err != nil || len(info.Notices) != 0 || info.Commits != 1 || info.Highlight != "zoë ünal" {
		t.Fatalf("%+v, %v", info, err)
	}
	_, info, err = LoadWith(data, Options{Exclude: []string{"docs/Über uns/ça va.md"}, Highlight: "Bob"})
	if err != nil || len(info.Notices) != 0 || info.Commits != 2 {
		t.Fatalf("%+v, %v", info, err)
	}
}
