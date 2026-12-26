package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

// writeTimes writes a history file with one commit at each committer time,
// by one author, and returns its path. With anonymize the names are replaced,
// as `export --anonymize` does.
func writeTimes(t *testing.T, name string, anonymize bool, times []int64) string {
	t.Helper()
	h := &history.History{Repo: "demo"}
	for i, ct := range times {
		tm := time.Unix(ct, 0).UTC()
		h.Commits = append(h.Commits, history.Commit{
			Hash: fmt.Sprintf("%07d", i+1), Short: fmt.Sprintf("%07d", i+1), Author: "Ada Lovelace",
			Date: tm.Format("2006-01-02"), Hour: float64(tm.Hour()), TZ: "Z", CTime: ct,
			Subject: "work", Changes: []history.Change{{Status: 'A', Path: fmt.Sprintf("src/f%d.go", i)}},
		})
	}
	meta := histfile.Meta{Name: "demo"}
	if anonymize {
		h = histfile.Anonymize(h)
		meta = histfile.Meta{Name: "anonymized", Anonymized: true}
	}
	var buf bytes.Buffer
	if err := histfile.Encode(&buf, h, meta, false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const start = 1_500_000_000

// steadyTimes is n commits an equal time apart over the given hours.
func steadyTimes(n, hours int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = start + int64(i)*int64(hours)*3600/int64(n)
	}
	return out
}

// burstTimes is n commits in one day, then 100 over three years.
func burstTimes(n int) []int64 {
	out := steadyTimes(n, 24)
	for i := 1; i <= 100; i++ {
		out = append(out, start+2*86400+int64(i)*3*365*86400/100)
	}
	return out
}

var commitLine = regexp.MustCompile(`(?m)^FRAME \d+ COMMIT (\d+)/\d+`)

// applied is the number of commits applied at each frame of a plain output.
func applied(t *testing.T, out string) []int {
	t.Helper()
	var got []int
	for _, m := range commitLine.FindAllStringSubmatch(out, -1) {
		n, _ := strconv.Atoi(m[1])
		got = append(got, n)
	}
	if len(got) == 0 {
		t.Fatalf("no frame in the output: %.200s", out)
	}
	return got
}

func plainRun(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := runCmd(append([]string{"--plain"}, args...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	return out
}

func TestPaceFlagValuesAreAccepted(t *testing.T) {
	r := replayRepo(t)
	for _, args := range [][]string{
		{"--pace", "commits"}, {"--pace", "time"}, {"--pace", "auto"},
		{"--pace", "TIME"}, {"--pace", " Auto "}, {"--pace=Commits"},
		{"--duration", "auto"}, {"--duration", "AUTO"}, {"--duration", " auto "}, {"--duration", "2.5"},
		{"--pace", "auto", "--duration", "auto"},
	} {
		code, _, errOut := runCmd(append(append([]string{"--plain", "--fps", "2"}, args...), r.Dir)...)
		if code != 0 {
			t.Errorf("%q: exit %d: %s", args, code, errOut)
		}
	}
}

func TestPaceAndDurationErrors(t *testing.T) {
	r := replayRepo(t)
	for _, c := range []struct {
		name string
		args []string
		msg  string
	}{
		{"unknown pace", []string{"--pace", "day"}, `repolapse: unknown pace "day": use commits, time or auto`},
		{"empty-looking pace", []string{"--pace", "tim e"}, `unknown pace "tim e"`},
		{"duration is a word", []string{"--duration", "abc"}, `invalid value "abc" for flag -duration`},
		{"duration unit", []string{"--duration", "10s"}, `invalid value "10s" for flag -duration`},
		{"duration zero", []string{"--duration", "0"}, "repolapse: --duration must be positive"},
		{"duration negative", []string{"--duration", "-3"}, "repolapse: --duration must be positive"},
		{"duration NaN", []string{"--duration", "NaN"}, "repolapse: --duration must be positive"},
		{"duration infinite", []string{"--duration", "inf"}, "repolapse: --duration must be positive"},
	} {
		for _, cmd := range [][]string{{"--plain"}, {"snapshot", "--frame", "1"}} {
			t.Run(c.name+" "+cmd[0], func(t *testing.T) {
				code, out, errOut := runCmd(append(append(append([]string{}, cmd...), c.args...), r.Dir)...)
				want := c.msg
				if cmd[0] == "snapshot" && strings.Contains(want, "must be positive") {
					want = "--duration positive"
				}
				if code != 2 || !strings.Contains(errOut, want) {
					t.Errorf("exit %d (want 2), stderr %q (want %q)", code, errOut, want)
				}
				if out != "" {
					t.Errorf("stdout should be empty: %.100q", out)
				}
			})
		}
	}
}

func TestPaceIsRefusedBeforeTheHistoryIsRead(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	for _, args := range [][]string{{"--pace", "day"}, {"snapshot", "--frame", "1", "--pace", "day"}, {"--duration", "abc"}} {
		code, _, errOut := runCmd(append(args, missing)...)
		if code != 2 || strings.Contains(errOut, "no such") {
			t.Errorf("%q: exit %d, %q: the history was read first", args, code, errOut)
		}
	}
}

func TestExportAndStatsTakeNeitherFlag(t *testing.T) {
	r := replayRepo(t)
	for _, cmd := range []string{"export", "stats"} {
		for _, flag := range [][]string{{"--pace", "time"}, {"--duration", "10"}, {"--duration", "auto"}} {
			code, out, errOut := runCmd(append(append([]string{cmd}, flag...), r.Dir)...)
			if code != 2 || !strings.Contains(errOut, "flag provided but not defined") || out != "" {
				t.Errorf("%s %v: exit %d, %q", cmd, flag, code, errOut)
			}
		}
	}
}

func TestPaceCommitsIsTheScheduleOfToday(t *testing.T) {
	r := replayRepo(t)
	want := plainRun(t, "--duration", "3", "--fps", "5", r.Dir)
	if got := plainRun(t, "--pace", "commits", "--duration", "3", "--fps", "5", r.Dir); got != want {
		t.Error("--pace commits differs from the output without a pace")
	}
	file := writeTimes(t, "h.json", false, steadyTimes(40, 400))
	want = plainRun(t, "--duration", "4", "--fps", "6", file)
	if got := plainRun(t, "--pace", "commits", "--duration", "4", "--fps", "6", file); got != want {
		t.Error("--pace commits differs from the output without a pace, for a file")
	}
	// The default of the program, with no flag at all, is auto for the length
	// and for the pace: a history of five commits gets the shortest automatic
	// length, 10 seconds.
	file = writeTimes(t, "d.json", false, steadyTimes(5, 10))
	got := plainRun(t, "--fps", "2", file)
	if n := strings.Count(got, "FRAME "); n != 20 {
		t.Errorf("default length gave %d frames at 2 fps, want 20", n)
	}
	if want := plainRun(t, "--duration", "auto", "--pace", "auto", "--fps", "2", file); got != want {
		t.Error("no flag differs from --duration auto --pace auto")
	}
}

// A repository with two long silences among commits six hours apart.
func gappyRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	for i := 0; i < 12; i++ {
		if i == 5 || i == 9 {
			r.Skip(30 * 24 * time.Hour)
		}
		r.Write(fmt.Sprintf("src/f%d.go", i), "x")
		r.Commit("commit")
	}
	return r
}

func TestPaceTimeChangesTheSchedule(t *testing.T) {
	r := gappyRepo(t)
	args := []string{"--duration", "4", "--fps", "6", r.Dir}
	commits := plainRun(t, append([]string{"--pace", "commits"}, args...)...)
	timed := plainRun(t, append([]string{"--pace", "time"}, args...)...)
	if commits == timed {
		t.Error("time and commits give the same output on a history with long silences")
	}
	// The number of frames does not depend on the pace.
	if a, b := strings.Count(commits, "FRAME "), strings.Count(timed, "FRAME "); a != 24 || b != 24 {
		t.Errorf("frames: %d and %d, want 24", a, b)
	}
	// Both end with all the commits.
	for name, out := range map[string]string{"commits": commits, "time": timed} {
		got := applied(t, out)
		if got[len(got)-1] != 12 {
			t.Errorf("%s: %d commits at the last frame", name, got[len(got)-1])
		}
	}
	// The same options are not changed by the repository being a file.
	if again := plainRun(t, append([]string{"--pace", "time"}, args...)...); again != timed {
		t.Error("two runs differ")
	}
}

func TestPaceWithHistoryFileAndAnonymisedFile(t *testing.T) {
	times := steadyTimes(120, 900)
	times[60] += 40 * 86400 // one long silence in the middle
	for i := 61; i < len(times); i++ {
		times[i] = times[60] + int64(i-60)*7500
	}
	plain := writeTimes(t, "a.json", false, times)
	anon := writeTimes(t, "b.json", true, times)
	for _, pace := range []string{"commits", "time", "auto"} {
		args := []string{"--pace", pace, "--duration", "6", "--fps", "8"}
		a := applied(t, plainRun(t, append(args, plain)...))
		b := applied(t, plainRun(t, append(args, anon)...))
		if len(a) != 48 || fmt.Sprint(a) != fmt.Sprint(b) {
			t.Errorf("%s: the anonymised file gives another schedule (%d frames)", pace, len(a))
		}
	}
	timeSchedule := applied(t, plainRun(t, "--pace", "time", "--duration", "6", "--fps", "8", plain))
	commitSchedule := applied(t, plainRun(t, "--pace", "commits", "--duration", "6", "--fps", "8", plain))
	if fmt.Sprint(timeSchedule) == fmt.Sprint(commitSchedule) {
		t.Error("time and commits give the same schedule on a file with a long silence")
	}
}

func TestAutoDurationAndAutoPaceInPlain(t *testing.T) {
	for _, c := range []struct {
		name  string
		times []int64
		want  replay.Pace
	}{
		{"steady", steadyTimes(400, 2400), replay.PaceTime},
		{"a burst, then silence", burstTimes(2000), replay.PaceCommits},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := writeTimes(t, "h.json", false, c.times)
			h := &history.History{}
			for _, ct := range c.times {
				h.Commits = append(h.Commits, history.Commit{CTime: ct})
			}
			secs := replay.AutoSeconds(h.Commits)
			if got := replay.AutoPace(h.Commits, secs); got != c.want {
				t.Fatalf("the rule picks %s, the test expects %s", got, c.want)
			}
			auto := plainRun(t, "--pace", "auto", "--duration", "auto", "--fps", "4", file)
			explicit := plainRun(t, "--pace", string(c.want), "--duration", strconv.FormatFloat(secs, 'f', -1, 64), "--fps", "4", file)
			if auto != explicit {
				t.Errorf("auto is not the same as %s for %v seconds", c.want, secs)
			}
			if n, want := strings.Count(auto, "FRAME "), int(secs)*4; n != want {
				t.Errorf("%d frames, want %d (%v s at 4 fps)", n, want, secs)
			}
		})
	}
}

func TestAutoDurationFollowsTheWindowAndTheFilter(t *testing.T) {
	// 400 commits over 100 days; a filter that keeps few of them is shorter.
	file := writeTimes(t, "h.json", false, steadyTimes(400, 2400))
	whole := strings.Count(plainRun(t, "--duration", "auto", "--fps", "1", file), "FRAME ")
	filtered := strings.Count(plainRun(t, "--duration", "auto", "--fps", "1", "--only", "src/f1*.go", file), "FRAME ")
	if filtered >= whole || whole < 10 || whole > 120 || filtered < 10 {
		t.Errorf("filter: %d frames for the whole history, %d filtered", whole, filtered)
	}

	// 30 commits a week apart: 15 s for the whole history, and 11 s (the
	// limit of half a second a commit) for the last 22 commits.
	r := testrepo.New(t)
	for i := 0; i < 30; i++ {
		r.Write(fmt.Sprintf("src/f%d.go", i), "x")
		r.Commit("commit")
		r.Skip(162 * time.Hour)
	}
	whole = strings.Count(plainRun(t, "--duration", "auto", "--fps", "1", r.Dir), "FRAME ")
	window := strings.Count(plainRun(t, "--duration", "auto", "--fps", "1", "--since", "2001-02-26T00:00:00", r.Dir), "FRAME ")
	if whole != 15 || window != 11 {
		t.Errorf("whole history %d s, window %d s, want 15 and 11", whole, window)
	}
	_, out, _ := runCmd("snapshot", "--duration", "auto", "--fps", "1", "--since", "2001-02-26T00:00:00", "--frame", "12", r.Dir)
	if out != "" {
		t.Error("--frame 12 is out of the range of 11 frames and should be refused")
	}
}

func TestSnapshotWithEachPace(t *testing.T) {
	r := gappyRepo(t)
	for _, pace := range []string{"commits", "time", "auto"} {
		for _, extra := range [][]string{{"--frame", "7"}, {"--at", "2001-02-10"}, {"--summary"}} {
			args := append([]string{"snapshot", "--pace", pace, "--duration", "4", "--fps", "6", "--size", "60x20", "--color", "none"}, extra...)
			code, out, errOut := runCmd(append(args, r.Dir)...)
			if code != 0 || out == "" || errOut != "" {
				t.Errorf("%s %v: exit %d, stderr %q", pace, extra, code, errOut)
			}
		}
	}
	// A frame of the time schedule shows a different state than the same
	// frame of the commits schedule on a history with long silences.
	frame := func(pace string) string {
		_, out, _ := runCmd("snapshot", "--pace", pace, "--duration", "4", "--fps", "6", "--size", "60x20", "--color", "none", "--frame", "11", r.Dir)
		return out
	}
	if frame("commits") == frame("time") {
		t.Error("frame 11 is the same with both paces")
	}
}

func TestSnapshotFrameRangeIsTheResolvedLength(t *testing.T) {
	file := writeTimes(t, "h.json", false, steadyTimes(400, 2400))
	h := make([]history.Commit, 400)
	for i, ct := range steadyTimes(400, 2400) {
		h[i].CTime = ct
	}
	frames := int(replay.AutoSeconds(h)) * 4
	code, _, errOut := runCmd("snapshot", "--duration", "auto", "--fps", "4", "--frame", strconv.Itoa(frames+1), file)
	if want := fmt.Sprintf("--frame must be between 1 and %d", frames); code != 2 || !strings.Contains(errOut, want) {
		t.Errorf("exit %d, %q, want %q", code, errOut, want)
	}
	if code, _, errOut := runCmd("snapshot", "--duration", "auto", "--fps", "4", "--frame", strconv.Itoa(frames), "--color", "none", file); code != 0 {
		t.Errorf("the last frame: exit %d: %s", code, errOut)
	}
}

func TestPacingLineIsNotWrittenWithoutATerminal(t *testing.T) {
	file := writeTimes(t, "h.json", false, steadyTimes(400, 2400))
	code, out, errOut := runCmd("--plain", "--pace", "auto", "--duration", "auto", "--fps", "1", file)
	if code != 0 || errOut != "" {
		t.Errorf("--plain: exit %d, stderr %q", code, errOut)
	}
	if strings.Contains(out, "(auto)") || strings.Contains(out, "replay:") || strings.Contains(out, "pace by") {
		t.Error("the pacing line is in the standard output")
	}
	code, out, errOut = runCmd("snapshot", "--pace", "auto", "--duration", "auto", "--fps", "1", "--frame", "1", "--color", "none", file)
	if code != 0 || errOut != "" || strings.Contains(out, "(auto)") || strings.Contains(out, "pace by") {
		t.Errorf("snapshot: exit %d, stderr %q", code, errOut)
	}
}

func TestPlainOutputHasNoNewKindOfLine(t *testing.T) {
	// No line of the plain format changes with a pace: the kinds of line are
	// those of the default.
	kinds := func(out string) map[string]bool {
		k := map[string]bool{}
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			w, _, _ := strings.Cut(l, " ")
			k[strings.SplitN(w, "\t", 2)[0]] = true
		}
		return k
	}
	file := writeTimes(t, "h.json", false, steadyTimes(60, 600))
	want := kinds(plainRun(t, "--duration", "2", "--fps", "3", file))
	for _, pace := range []string{"time", "auto"} {
		got := kinds(plainRun(t, "--pace", pace, "--duration", "auto", "--fps", "3", file))
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("--pace %s: kinds of line %v, want %v", pace, got, want)
		}
	}
}

func TestReportPacing(t *testing.T) {
	for _, c := range []struct {
		r    replay.Resolved
		want string
	}{
		{replay.Resolved{Timing: replay.Timing{Pace: replay.PaceTime}, Seconds: 49, AutoDuration: true, AutoPace: true}, "replay: 49 s (auto), pace by time (auto)\n"},
		{replay.Resolved{Timing: replay.Timing{Pace: replay.PaceCommits}, Seconds: 49, AutoDuration: true}, "replay: 49 s (auto), pace by commits\n"},
		{replay.Resolved{Timing: replay.Timing{Pace: replay.PaceTime}, Seconds: 60, AutoPace: true}, "replay: 60 s, pace by time (auto)\n"},
		{replay.Resolved{Timing: replay.Timing{Pace: replay.PaceTime}, Seconds: 2.5, AutoPace: true}, "replay: 2.5 s, pace by time (auto)\n"},
		{replay.Resolved{Timing: replay.Timing{Pace: replay.PaceTime}, Seconds: 60}, ""},
	} {
		var buf bytes.Buffer
		reportPacing(&buf, c.r)
		if buf.String() != c.want {
			t.Errorf("reportPacing(%+v) = %q, want %q", c.r, buf.String(), c.want)
		}
	}
}

func TestDurationFlagValue(t *testing.T) {
	var d durationValue
	if err := d.Set(" Auto "); err != nil || !d.Auto || d.String() != "auto" {
		t.Errorf("auto: %+v, %v", d, err)
	}
	if err := d.Set("12.5"); err != nil || d.Auto || d.Seconds != 12.5 || d.String() != "12.5" {
		t.Errorf("12.5: %+v, %v", d, err)
	}
	if err := d.Set("x"); err == nil {
		t.Error("a word that is not auto was accepted")
	}
}

func TestHelpNamesTheFlags(t *testing.T) {
	_, _, errOut := runCmd("-h")
	for _, want := range []string{"-pace", "-duration", "auto", "(default auto)"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("the help does not mention %q", want)
		}
	}
	_, _, errOut = runCmd("snapshot", "-h")
	if !strings.Contains(errOut, "-pace") {
		t.Error("the help of snapshot does not mention -pace")
	}
}
