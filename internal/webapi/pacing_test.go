package webapi

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/replay"
)

// timed is a history of n commits, one every step seconds from 2015, each
// adding a file.
func timed(n int, step int64) *history.History {
	h := &history.History{}
	for i := 0; i < n; i++ {
		ct := 1_420_070_400 + int64(i)*step
		h.Commits = append(h.Commits, history.Commit{
			Hash: fmt.Sprintf("%040d", i), Short: fmt.Sprintf("%07d", i), Author: "Ada",
			Date: time.Unix(ct, 0).UTC().Format("2006-01-02"), Hour: 12, TZ: "Z", Subject: "s", CTime: ct,
			Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("src/f%d.go", i)}},
		})
	}
	return h
}

// steadyData is a history that `auto` plays by date: 300 commits, two days
// apart, so about 31 seconds.
func steadyData(t *testing.T) (*history.History, []byte) {
	h := timed(300, 2*86400)
	return h, encode(t, h)
}

func TestInfoSaysWhatWasResolved(t *testing.T) {
	h, data := steadyData(t)
	if replay.AutoPace(h.Commits, replay.AutoSeconds(h.Commits)) != replay.PaceTime {
		t.Fatal("the test history should be played by date")
	}
	_, info, err := Load(data, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The same length and pace as the command line gives the same history.
	want := replay.Pacing{Pace: replay.PaceAuto, AutoDuration: true}.Resolve(h, 24)
	if info.Seconds != want.Seconds || info.Frames != want.Frames || info.Pace != "time" || !info.AutoDuration || !info.AutoPace {
		t.Errorf("%+v, want %+v", info, want)
	}
	if info.Steps <= info.Frames {
		t.Errorf("steps %d do not include the held picture (%d frames)", info.Steps, info.Frames)
	}
}

func TestOptionsPaceAndLength(t *testing.T) {
	h, data := steadyData(t)
	auto := replay.AutoSeconds(h.Commits)
	for _, c := range []struct {
		name string
		o    Options
		want Info
	}{
		{"commits, number", Options{Pace: "commits", Duration: 20}, Info{Seconds: 20, Pace: "commits", Frames: 480}},
		{"time, number", Options{Pace: "time", Duration: 20}, Info{Seconds: 20, Pace: "time", Frames: 480}},
		{"any case and spaces", Options{Pace: " Time ", Duration: 20}, Info{Seconds: 20, Pace: "time", Frames: 480}},
		{"auto pace, number", Options{Pace: "AUTO", Duration: 20}, Info{Seconds: 20, Pace: "time", Frames: 480, AutoPace: true}},
		{"commits, auto length", Options{Pace: "commits", AutoDuration: true}, Info{Seconds: auto, Pace: "commits", Frames: int(auto) * 24, AutoDuration: true}},
		{"auto length wins over a number", Options{Pace: "time", AutoDuration: true, Duration: 5}, Info{Seconds: auto, Pace: "time", Frames: int(auto) * 24, AutoDuration: true}},
		{"nothing", Options{}, Info{Seconds: auto, Pace: "time", Frames: int(auto) * 24, AutoDuration: true, AutoPace: true}},
		{"smallest and largest length", Options{Pace: "commits", Duration: 0.1}, Info{Seconds: 0.1, Pace: "commits", Frames: 2}},
		{"largest", Options{Pace: "commits", Duration: MaxDuration}, Info{Seconds: MaxDuration, Pace: "commits", Frames: 14400}},
	} {
		_, info, err := LoadWith(data, c.o)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if info.Seconds != c.want.Seconds || info.Pace != c.want.Pace || info.Frames != c.want.Frames ||
			info.AutoDuration != c.want.AutoDuration || info.AutoPace != c.want.AutoPace {
			t.Errorf("%s: %+v, want %+v", c.name, info, c.want)
		}
	}
}

func TestOptionsRefusals(t *testing.T) {
	_, data := steadyData(t)
	for name, o := range map[string]Options{
		"unknown pace":      {Pace: "weekly"},
		"negative length":   {Duration: -1},
		"NaN length":        {Duration: math.NaN()},
		"too long":          {Duration: MaxDuration + 1},
		"unknown pace, too": {Pace: "x", AutoDuration: true},
	} {
		if p, _, err := LoadWith(data, o); err == nil || p != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, _, err := LoadWith(data, Options{Pace: "weekly"}); err == nil || !strings.Contains(err.Error(), `unknown pace "weekly"`) {
		t.Errorf("message: %v", err)
	}
}

// A link with `t` and no length plays 60 seconds, and one with `t` and no
// pace plays by commit, each on its own, so that an old link shows the same
// moment. A value in the link always wins.
func TestLinkWithAStartKeepsTheOldDefaults(t *testing.T) {
	h, data := steadyData(t)
	pace60 := string(replay.AutoPace(h.Commits, 60)) // what `auto` picks at 60 seconds
	type want struct {
		seconds float64
		pace    string
		autoD   bool
		autoP   bool
	}
	for _, c := range []struct {
		name string
		o    Options
		want want
	}{
		{"t alone", Options{HasStart: true}, want{60, "commits", false, false}},
		{"t and a length", Options{HasStart: true, Duration: 30}, want{30, "commits", false, false}},
		{"t and an auto length", Options{HasStart: true, AutoDuration: true}, want{31, "commits", true, false}},
		{"t and a pace", Options{HasStart: true, Pace: "time"}, want{60, "time", false, false}},
		{"t and an auto pace", Options{HasStart: true, Pace: "auto"}, want{60, pace60, false, true}},
		{"t, a length and a pace", Options{HasStart: true, Duration: 30, Pace: "time"}, want{30, "time", false, false}},
		{"no t, nothing", Options{}, want{31, "time", true, true}},
		{"no t, a length", Options{Duration: 30}, want{30, "time", false, true}},
	} {
		_, info, err := LoadWith(data, c.o)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if info.Seconds != c.want.seconds || info.Pace != c.want.pace || info.AutoDuration != c.want.autoD || info.AutoPace != c.want.autoP {
			t.Errorf("%s: %v s, %s, auto %v %v; want %+v", c.name, info.Seconds, info.Pace, info.AutoDuration, info.AutoPace, c.want)
		}
	}
	if LinkStartDuration != 60 || LinkStartPace != replay.PaceCommits {
		t.Errorf("the defaults of the old links are %v and %v", LinkStartDuration, LinkStartPace)
	}
}

// The panel changes the pace and the length without the file: the player
// keeps the history, so the bytes can be gone, and the result is what a load
// with the same options gives.
func TestSetPacingDoesNotReadTheFileAgain(t *testing.T) {
	h, data := steadyData(t)
	p, _, err := Load(data, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i := range data { // a second decode of the file would fail
		data[i] = 0
	}
	if _, _, err := histfile.Decode(bytes.NewReader(data), 0); err == nil {
		t.Fatal("the bytes should be unusable")
	}
	for _, c := range []struct {
		pace string
		dur  float64
		auto bool
	}{{"commits", 45, false}, {"time", 20, false}, {"auto", 0, true}, {"commits", 0, true}, {"", 0, false}} {
		got, err := p.SetPacing(c.pace, c.dur, c.auto)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if got.Frames <= 0 || got.Steps != p.r.Steps() || p.r.Frames() != got.Frames || got.FPS != 24 {
			t.Errorf("%+v: %+v", c, got)
		}
		if tm := p.r.Timing(); tm.Frames != got.Frames || string(tm.Pace) != got.Pace {
			t.Errorf("%+v: replay timing %+v, info %+v", c, tm, got)
		}
		// The same as the program resolves for the same values.
		want := replay.Pacing{Pace: replay.Pace(c.pace), Duration: c.dur, AutoDuration: c.auto}.Resolve(h, 24)
		if got.Seconds != want.Seconds || got.Pace != string(want.Pace) || got.AutoDuration != want.AutoDuration || got.AutoPace != want.AutoPace || got.Frames != want.Frames {
			t.Errorf("%+v: %+v, want %+v", c, got, want)
		}
	}
	// The picture can be drawn after the change.
	if _, err := p.SetPacing("commits", 20, false); err != nil {
		t.Fatal(err)
	}
	if len(grid(t, p, p.r.Steps())) == 0 {
		t.Error("no picture")
	}
}

func TestSetPacingRefusesWhatLoadRefuses(t *testing.T) {
	_, data := steadyData(t)
	p, _, err := Load(data, 20, 24)
	if err != nil {
		t.Fatal(err)
	}
	before := p.r.Timing()
	steps := p.r.Steps()
	for name, c := range map[string]struct {
		pace string
		dur  float64
	}{
		"unknown pace": {"weekly", 20}, "negative": {"time", -1}, "NaN": {"time", math.NaN()}, "too long": {"time", MaxDuration + 1},
	} {
		if _, err := p.SetPacing(c.pace, c.dur, false); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if p.r.Timing() != before || p.r.Steps() != steps {
			t.Errorf("%s: the replay changed", name)
		}
	}
}
