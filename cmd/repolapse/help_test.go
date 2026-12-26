package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestGeneralHelpFitsInAScreen(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"-help"}, {"help"}, {"help", "help"}} {
		code, out, errOut := runCmd(args...)
		if code != 0 || errOut != "" {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
		if n := strings.Count(out, "\n"); n > 24 {
			t.Errorf("%v: %d lines, at most 24", args, n)
		}
		for _, want := range []string{"usage: repolapse", "terminal", "export", "stats", "help", "COMMAND -h", "./terminal"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: the help lacks %q", args, want)
			}
		}
		examples := 0
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "  repolapse ") {
				examples++
			}
		}
		if examples != 4 {
			t.Errorf("%v: %d examples, want 4", args, examples)
		}
		if strings.Contains(out, "record") || strings.Contains(out, "snapshot") {
			t.Errorf("%v: the help names a command that is gone", args)
		}
	}
}

func TestCommandHelpIsInGroupsOnTheStandardOutput(t *testing.T) {
	titles := []string{"Which part of the history:", "How it is drawn:", "How it is saved:", "Other:"}
	for _, cmd := range []string{"terminal", "export", "stats"} {
		code, out, errOut := runCmd(cmd, "-h")
		if code != 0 || errOut != "" {
			t.Fatalf("%s -h: exit %d, stderr %q", cmd, code, errOut)
		}
		for _, form := range [][]string{{cmd, "--help"}, {cmd, "-help"}, {"help", cmd}, {cmd, "--since", "x", "-h"}} {
			code, again, errOut := runCmd(form...)
			if code != 0 || errOut != "" || again != out {
				t.Errorf("%v: exit %d, stderr %q, and the help differs from that of %s -h", form, code, errOut, cmd)
			}
		}
		if !strings.HasPrefix(out, "usage: repolapse ") {
			t.Errorf("%s: no usage line: %.60q", cmd, out)
		}
		// The groups come in order, and a long option has two dashes.
		pos := -1
		for _, title := range titles {
			i := strings.Index(out, "\n"+title+"\n")
			if i < 0 {
				// A command has the groups it has options for.
				if cmd != "terminal" && title == "How it is drawn:" || cmd == "stats" && title == "How it is saved:" {
					continue
				}
				t.Errorf("%s: no group %q", cmd, title)
				continue
			}
			if i < pos {
				t.Errorf("%s: group %q is out of order", cmd, title)
			}
			pos = i
		}
		if !regexp.MustCompile(`(?m)^  --since `).MatchString(out) || regexp.MustCompile(`(?m)^  -[a-z]{2,}`).MatchString(out) {
			t.Errorf("%s: long options must have two dashes:\n%s", cmd, out)
		}
	}
	_, out, _ := runCmd("terminal", "-h")
	for _, want := range []string{"export --anonymize", "names of authors and files", "(only with -o)", "(only with -o FILE.png)", "(only without -o)", "./terminal"} {
		if !strings.Contains(out, want) {
			t.Errorf("the help of terminal lacks %q", want)
		}
	}
	// The groups of terminal: where each option is.
	for title, names := range map[string][]string{
		"How it is saved:":           {"-o", "--size", "--font", "--at"},
		"How it is drawn:":           {"--style", "--hud", "--duration", "--pace", "--fps", "--color", "--plain"},
		"Which part of the history:": {"--since", "--until", "--only", "--exclude"},
	} {
		i := strings.Index(out, "\n"+title+"\n")
		rest := out[i+1:]
		if j := strings.Index(rest, "\n\n"); j >= 0 {
			rest = rest[:j]
		}
		for _, n := range names {
			if !strings.Contains(rest, "\n  "+n+" ") && !strings.Contains(rest, "\n  "+n+"\n") {
				t.Errorf("%s is not under %q", n, title)
			}
		}
	}
}

// After a mistake the help is the usage line and the way to the help, on the
// standard error, with status 2.
func TestAMistakeGivesTheUsageLineOnTheStandardError(t *testing.T) {
	r := replayRepo(t)
	for _, args := range [][]string{
		nil,
		{r.Dir, r.Dir},
		{"--no-such-flag", r.Dir},
		{"terminal"},
		{"terminal", "--no-such-flag"},
		{"export"},
		{"export", "--bogus"},
		{"stats"},
		{"stats", r.Dir, r.Dir},
		{"stats", "--bogus"},
		{"record", "-o", "x.gif", r.Dir},
		{"snapshot", "--frame", "1", r.Dir},
	} {
		code, out, errOut := runCmd(args...)
		if code != 2 || out != "" {
			t.Errorf("%v: exit %d, stdout %q", args, code, out)
		}
		if !strings.Contains(errOut, "usage: repolapse ") || !strings.Contains(errOut, "-h") || strings.Count(errOut, "\n") > 5 {
			t.Errorf("%v: stderr is not a usage line and a way to the help:\n%s", args, errOut)
		}
		if strings.Contains(errOut, "How it is drawn") {
			t.Errorf("%v: the options are all listed after a mistake", args)
		}
	}
	code, out, errOut := runCmd("help", "nothing")
	if code != 2 || out != "" || !strings.Contains(errOut, "no command called nothing") {
		t.Errorf("help nothing: exit %d, %q, %q", code, out, errOut)
	}
}
