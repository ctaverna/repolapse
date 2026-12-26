package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each option that does not work with an output is refused before the history is
// read, with a message that names it and says where it works.
func TestOptionsThatDoNotApplyAreRefused(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-history")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"size on the screen", []string{"--size", "640x384"}, "--size works only with -o"},
		{"font on the screen", []string{"--font", "x.ttf"}, "--font works only with -o"},
		{"size as text", []string{"--plain", "--size", "640x384"}, "--size works only with -o"},
		{"font as text", []string{"--plain", "--font", "x.ttf"}, "--font works only with -o"},
		{"at on the screen", []string{"--at", "2020-01-01"}, "--at works only with -o FILE.png"},
		{"at as text", []string{"--plain", "--at", "2020-01-01"}, "--at works only with -o FILE.png"},
		{"at in an MP4", []string{"-o", filepath.Join(dir, "a.mp4"), "--at", "2020-01-01"}, "--at works only with -o FILE.png"},
		{"at in a GIF", []string{"-o", filepath.Join(dir, "a.gif"), "--at", "2020-01-01"}, "--at works only with -o FILE.png"},
		{"color in an MP4", []string{"-o", filepath.Join(dir, "a.mp4"), "--color", "none"}, "--color works only without -o"},
		{"color in a GIF", []string{"-o", filepath.Join(dir, "a.gif"), "--color", "none"}, "--color works only without -o"},
		{"color in a PNG", []string{"-o", filepath.Join(dir, "a.png"), "--color", "none"}, "--color works only without -o"},
		{"plain in an MP4", []string{"-o", filepath.Join(dir, "a.mp4"), "--plain"}, "--plain works only without -o"},
		{"plain in a GIF", []string{"-o", filepath.Join(dir, "a.gif"), "--plain"}, "--plain works only without -o"},
		{"plain in a PNG", []string{"-o", filepath.Join(dir, "a.png"), "--plain"}, "--plain works only without -o"},
	}
	for _, tc := range cases {
		for _, form := range [][]string{nil, {"terminal"}} {
			args := append(append(append([]string{}, form...), tc.args...), missing)
			code, out, errOut := runCmd(args...)
			if code != 2 || out != "" || !strings.Contains(errOut, tc.want) || strings.Contains(errOut, "no-such-history") {
				t.Errorf("%s %v: exit %d, stdout %q, stderr %q; want %q", tc.name, form, code, out, errOut, tc.want)
			}
		}
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("files were made: %v", got)
	}
}

func TestOptionsThatApplyAreAccepted(t *testing.T) {
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--plain", "--color", "none"},
		{"-o", filepath.Join(dir, "a.png"), "--size", "640x384", "--at", "2020-01-06"},
		{"-o", filepath.Join(dir, "a.gif"), "--size", "640x384"},
	} {
		if code, _, errOut := runCmd(append(append(args, "--duration", "1", "--fps", "2"), src)...); code != 0 {
			t.Errorf("%v: exit %d: %s", args, code, errOut)
		}
	}
}

// repolapse ARGS is repolapse terminal ARGS, whatever the output.
func TestShortFormIsTheTerminalCommand(t *testing.T) {
	src := historyFile(t, recordHistory(6, 80))
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--plain", "--duration", "2", "--fps", "3", src},
		{"--plain", "--style", "petri", "--duration", "2", "--fps", "3", src},
		{"--duration", "2", "--fps", "3", src},
		{"--version"},
		{"--fps", "0", src},
		{src, "extra"},
		{"--no-such-flag"},
		{"-h"},
	} {
		c1, o1, e1 := runCmd(args...)
		c2, o2, e2 := runCmd(append([]string{"terminal"}, args...)...)
		if args[0] == "-h" {
			// Alone, -h is the help of the program; after terminal, that of the command.
			continue
		}
		if c1 != c2 || o1 != o2 || e1 != e2 {
			t.Errorf("%v: the short form gave %d %q %q, terminal gave %d %q %q", args, c1, o1, e1, c2, o2, e2)
		}
	}
	var files [][]byte
	for i, form := range [][]string{nil, {"terminal"}} {
		out := filepath.Join(dir, string(rune('a'+i))+".gif")
		args := append(append([]string{}, form...), "-o", out, "--duration", "1", "--fps", "2", "--size", "640x384", src)
		if code, _, errOut := runCmd(args...); code != 0 {
			t.Fatalf("%v: exit %d: %s", form, code, errOut)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, data)
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("the GIF of the short form differs from that of terminal")
	}
}

// Every command takes its options before, between and after the other arguments.
func TestEveryCommandTakesOptionsAfterTheArgument(t *testing.T) {
	r := exportRepo(t)
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"stats", []string{"stats", r.Dir, "--only", "doc"}, "commits:    1\n"},
		{"stats between", []string{"stats", "--since", "1990-01-01T00:00:00", r.Dir, "--only", "doc"}, "commits:    1\n"},
		{"export", []string{"export", r.Dir, "--anonymize", "--only", "doc"}, "\"anonymized\""},
		{"terminal", []string{"terminal", r.Dir, "--plain", "--only", "doc", "--duration", "1", "--fps", "1"}, "TOTAL files=1"},
		{"short form", []string{r.Dir, "--plain", "--only", "doc", "--duration", "1", "--fps", "1"}, "TOTAL files=1"},
	}
	for _, tc := range cases {
		code, out, errOut := runCmd(tc.args...)
		if code != 0 || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %q", tc.name, code, out, errOut, tc.want)
		}
	}
	file := filepath.Join(dir, "h.json")
	if code, _, errOut := runCmd("export", r.Dir, "-o", file); code != 0 {
		t.Errorf("export -o after the argument: exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(file); err != nil {
		t.Error(err)
	}
}

// --since, --until, --only, --exclude and --clone-timeout are in every command that
// reads a history, with the same text.
func TestReadingOptionsAreTheSameInEveryCommand(t *testing.T) {
	var texts []map[string]string
	for _, cmd := range []string{"terminal", "export", "stats"} {
		code, out, errOut := runCmd(cmd, "-h")
		if code != 0 || errOut != "" {
			t.Fatalf("%s -h: exit %d: %s", cmd, code, errOut)
		}
		got := map[string]string{}
		for _, name := range []string{"since", "until", "only", "exclude", "clone-timeout"} {
			i := strings.Index(out, "  --"+name)
			if i < 0 {
				t.Fatalf("%s: no --%s in the help", cmd, name)
			}
			// The option and its text, up to the next option.
			rest := out[i+2:]
			if j := strings.Index(rest, "\n  -"); j >= 0 {
				rest = rest[:j]
			}
			if j := strings.Index(rest, "\n\n"); j >= 0 {
				rest = rest[:j]
			}
			got[name] = strings.TrimSpace(rest)
		}
		texts = append(texts, got)
	}
	for _, other := range texts[1:] {
		for name, want := range texts[0] {
			if other[name] != want {
				t.Errorf("--%s has a different text:\n%s\n%s", name, want, other[name])
			}
		}
	}
}
