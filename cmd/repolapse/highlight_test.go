package main

import (
	"strings"
	"testing"
)

// --highlight does not change the plain output, whatever the style.
func TestHighlightPlainUnchanged(t *testing.T) {
	r := exportRepo(t)
	for _, style := range []string{"skyline", "treemap", "petri"} {
		want, _, code := runCLI(t, "--plain", "--style", style, "--duration", "5", r.Dir)
		if code != 0 {
			t.Fatalf("%s: exit %d", style, code)
		}
		got, errOut, code := runCLI(t, "--plain", "--style", style, "--duration", "5", "--highlight", " grace hopper ", r.Dir)
		if code != 0 || got != want || errOut != "" {
			t.Errorf("%s: exit %d, stderr %q, output changed: %v", style, code, errOut, got != want)
		}
	}
}

func TestHighlightUnknownAuthor(t *testing.T) {
	r := exportRepo(t)
	for _, args := range [][]string{{"--plain"}, {"--plain", "--style", "petri"}, {"snapshot", "--frame", "1"}} {
		for _, name := range []string{"Nobody", "Grace", "Hopper"} {
			out, errOut, code := runCLI(t, append(args, "--highlight", name, r.Dir)...)
			if want := "repolapse: no author named \"" + name + "\"\n"; code != 1 || errOut != want || out != "" {
				t.Errorf("%v %q: exit %d, stderr %q, stdout %q", args, name, code, errOut, out)
			}
		}
	}
	// A name looked up in the filtered history: the commits of Grace are gone.
	_, errOut, code := runCLI(t, "--plain", "--only", "src", "--highlight", "Grace Hopper", r.Dir)
	if code != 1 || !strings.Contains(errOut, "no author named \"Grace Hopper\"") {
		t.Errorf("with a filter: exit %d: %s", code, errOut)
	}
	if _, errOut, code := runCLI(t, "--plain", "--only", "doc", "--highlight", "grace hopper", r.Dir); code != 0 {
		t.Errorf("with a filter, known name: exit %d: %s", code, errOut)
	}
	// The other commands do not take it.
	for _, cmd := range []string{"export", "stats"} {
		if _, _, code := runCLI(t, cmd, "--highlight", "Grace Hopper", r.Dir); code != 2 {
			t.Errorf("%s: exit %d, want 2", cmd, code)
		}
	}
}

// With colours, the snapshot changes with the highlight; without, it does not.
func TestHighlightSnapshot(t *testing.T) {
	r := exportRepo(t)
	for _, style := range []string{"skyline", "treemap", "petri"} {
		snap := func(color string, extra ...string) string {
			args := append([]string{"snapshot", "--style", style, "--color", color, "--summary", "--size", "100x30"}, extra...)
			out, errOut, code := runCLI(t, append(args, r.Dir)...)
			if code != 0 {
				t.Fatalf("%s: exit %d: %s", style, code, errOut)
			}
			return out
		}
		if snap("truecolor") == snap("truecolor", "--highlight", "Grace Hopper") {
			t.Errorf("%s: the highlight changes nothing", style)
		}
		if snap("none") != snap("none", "--highlight", "Grace Hopper") {
			t.Errorf("%s: the highlight changes the output with --color none", style)
		}
	}
}
