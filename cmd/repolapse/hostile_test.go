package main

import (
	"context"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	tcolor "github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/source"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

// A repository is someone else's data. Names, subjects and paths in it can hold
// anything: the escape that clears a screen or sets a title, a bell, a tab or a
// line break that breaks the format. None of it may reach the terminal of whoever
// replays the repository.

const (
	esc  = "\x1b"
	bel  = "\x07"
	csi  = esc + "[31m"
	osc  = esc + "]0;PWNED" + bel
	home = esc + "[2J" + esc + "[H"
)

// hostileRepo has these in the author, the subject and, where the system allows
// it, in the names of a directory and a file.
func hostileRepo(t *testing.T) *testrepo.Repo {
	t.Helper()
	r := testrepo.New(t)
	r.Author("Eve" + home + "cleared" + "\t" + "tab")
	if runtime.GOOS != "windows" { // control characters are not allowed in Windows file names
		r.Write("d"+osc+"ir/f.txt", "x")
		r.Write("bad"+csi+"RED"+esc+"[0m_file.txt", "x")
	} else {
		r.Write("dir/f.txt", "x")
	}
	r.Commit("subject " + csi + "red" + esc + "[0m\nsecond line")
	return r
}

// controlBytes counts the bytes that must not come out of a command that is
// not meant to write them: ESC, BEL, and the other C0 controls except the line
// ends and the tab of the formats.
var controlBytes = regexp.MustCompile("[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")

func assertClean(t *testing.T, what, out string) {
	t.Helper()
	if strings.Contains(out, esc) || strings.Contains(out, bel) {
		t.Errorf("%s: the output has an escape or a bell: %q", what, firstLine(out, esc, bel))
	}
	if controlBytes.MatchString(out) {
		t.Errorf("%s: the output has a control character", what)
	}
	// C1 controls, written as UTF-8 (U+0080 to U+009F), which some terminals obey.
	for _, r := range out {
		if r >= 0x80 && r <= 0x9f {
			t.Errorf("%s: the output has the C1 control U+%04X", what, r)
			break
		}
	}
}

func firstLine(out string, needles ...string) string {
	for _, line := range strings.Split(out, "\n") {
		for _, n := range needles {
			if strings.Contains(line, n) {
				return line
			}
		}
	}
	return ""
}

func TestPlainOutputHoldsNothingFromTheRepositoryThatCommandsATerminal(t *testing.T) {
	r := hostileRepo(t)
	code, out, errOut := runCmd("--plain", r.Dir, "--duration", "1", "--fps", "2")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	assertClean(t, "--plain", out)
	// The format survives: a BUILDING line has three fields, an AUTHOR line two.
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "BUILDING "):
			if n := strings.Count(line, "\t"); n != 2 {
				t.Errorf("a BUILDING line has %d tabs, want 2: %q", n, line)
			}
		case strings.HasPrefix(line, "AUTHOR "):
			if n := strings.Count(line, "\t"); n != 1 {
				t.Errorf("an AUTHOR line has %d tabs, want 1: %q", n, line)
			}
		}
	}
	if !strings.Contains(out, "Eve") {
		t.Errorf("the author is gone altogether: the name should be kept, cleaned")
	}
}

func TestStatsOutputHoldsNothingFromTheRepositoryThatCommandsATerminal(t *testing.T) {
	r := hostileRepo(t)
	code, out, errOut := runCmd("stats", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	assertClean(t, "stats", out)
	if !strings.Contains(out, "subject") {
		t.Errorf("the subject is gone altogether: %q", out)
	}
}

// frameText draws the first frame of the replay of a repository for a terminal
// with the colours of mode, as the player does.
func frameText(t *testing.T, dir, mode string) string {
	t.Helper()
	src, err := source.Open(context.Background(), dir, source.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	m, err := tcolor.ParseMode(mode, os.Getenv, true)
	if err != nil {
		t.Fatal(err)
	}
	resolved := replay.DefaultPacing.Resolve(src.History, 1)
	rp := replay.New(src.History, src.Meta.Name, resolved.Timing, 1)
	rp.SetSize(100, 30)
	return tcolor.Encode(rp.Grid(1), m)
}

func TestTheFramesOfTheTerminalHoldNothingFromTheRepositoryThatCommandsATerminal(t *testing.T) {
	r := hostileRepo(t)
	// Without colour there is no escape at all.
	out := frameText(t, r.Dir, "none")
	assertClean(t, "terminal, no colour", strings.ReplaceAll(out, "\r\n", "\n"))

	// With colour, the escapes are the encoder's colour changes and nothing else.
	out = frameText(t, r.Dir, "truecolor")
	own := regexp.MustCompile("\x1b\\[[0-9;]*m")
	assertClean(t, "terminal, true colour", strings.ReplaceAll(own.ReplaceAllString(out, ""), "\r\n", "\n"))
	if strings.Contains(out, "PWNED") {
		t.Errorf("the text of a title sequence came through: it should have been cleaned to spaces")
	}
}

func TestCleanKeepsFineNamesAndRemovesTheRest(t *testing.T) {
	if got := skyline.Clean("a" + osc + "b\n\tc"); strings.ContainsAny(got, esc+bel+"\n\t") {
		t.Errorf("Clean left a control character: %q", got)
	}
	if got := skyline.Clean("plain name 1.0 — ünïcode ✓"); got != "plain name 1.0 — ünïcode ✓" {
		t.Errorf("Clean changed a name that was fine: %q", got)
	}
	// Right-to-left override and other invisible direction marks are turned into spaces.
	if got := skyline.Clean("evil\u202egnp.exe"); strings.ContainsRune(got, '\u202e') {
		t.Errorf("Clean left a direction override: %q", got)
	}
	// Bytes that are not UTF-8 do not crash it or come out as they went in.
	if got := skyline.Clean("a\xffb\xc0"); !utf8.ValidString(got) || strings.IndexByte(got, 0xff) >= 0 || strings.IndexByte(got, 0xc0) >= 0 {
		t.Errorf("Clean passed on bytes that are not UTF-8: %q", got)
	}
}
