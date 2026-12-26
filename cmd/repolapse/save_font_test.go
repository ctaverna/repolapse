package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/ctaverna/repolapse/internal/testffmpeg"
)

func TestFontThatIsNotAFontStopsBeforeTheHistoryIsRead(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "a.gif")
	missingHistory := filepath.Join(dir, "no-such-history")
	text := filepath.Join(dir, "text.ttf")
	cut := filepath.Join(dir, "cut.otf")
	if err := os.WriteFile(text, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cut, goregular.TTF[:2000], 0o644); err != nil {
		t.Fatal(err)
	}
	for name, font := range map[string]string{
		"missing": filepath.Join(dir, "none.ttf"), "folder": dir, "text": text, "truncated": cut,
	} {
		stdout, stderr, code := terminal(t, "-o", out, "--font", font, missingHistory)
		if code != 1 || stdout != "" {
			t.Errorf("%s: exit %d: %s", name, code, stderr)
		}
		if !strings.Contains(stderr, "--font") || strings.Contains(stderr, "no-such-history") {
			t.Errorf("%s: the message:\n%s", name, stderr)
		}
	}
	// Before ffmpeg is looked for, too.
	testffmpeg.NoFFmpeg(t)
	_, stderr, code := terminal(t, "-o", filepath.Join(dir, "a.mp4"), "--font", text, missingHistory)
	if code != 1 || !strings.Contains(stderr, "--font") {
		t.Errorf("an MP4: exit %d: %s", code, stderr)
	}
	for _, e := range names(t, dir) {
		if e == "a.gif" || e == "a.mp4" || strings.HasPrefix(e, ".repolapse") {
			t.Errorf("%s was made", e)
		}
	}
	// A usage error still comes first.
	_, _, code = terminal(t, "-o", out, "--font", text, "--fps", "0", missingHistory)
	if code != 2 {
		t.Errorf("exit %d for a usage error with a bad font", code)
	}
}

func TestMissingCharactersAreSaidInOneLine(t *testing.T) {
	h := recordHistory(8, 80)
	for i := range h.Commits {
		h.Commits[i].Author = "漢字" + string(rune('A'+i%3))
	}
	src := historyFile(t, h)
	dir := t.TempDir()
	out := filepath.Join(dir, "cjk.gif")
	_, stderr, code := terminal(t, "-o", out, "--duration", "1", "--fps", "4", src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	var said []string
	for _, l := range lines {
		if strings.Contains(l, "no glyph") {
			said = append(said, l)
		}
	}
	if len(said) != 1 {
		t.Fatalf("%d lines about missing characters:\n%s", len(said), stderr)
	}
	line := said[0]
	for _, want := range []string{"2 different characters have no glyph", "U+5B57 U+6F22", "--font FILE"} {
		if !strings.Contains(line, want) {
			t.Errorf("the line does not say %q:\n%s", want, line)
		}
	}
	if lines[len(lines)-1] != line {
		t.Errorf("the line is not the last:\n%s", stderr)
	}

	// With a font that has no Chinese either.
	font := filepath.Join(dir, "regular.ttf")
	if err := os.WriteFile(font, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr2, code := terminal(t, "-o", out, "--duration", "1", "--fps", "4", "--font", font, src)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr2)
	}
	if !strings.Contains(stderr2, "2 different characters have no glyph") || !strings.Contains(stderr2, "the font of --font does not have them either") {
		t.Errorf("with a font:\n%s", stderr2)
	}
	// A history with nothing to miss says nothing.
	_, stderr3, code := terminal(t, "-o", out, "--duration", "1", "--fps", "4", historyFile(t, recordHistory(4, 80)))
	if code != 0 || strings.Contains(stderr3, "no glyph") {
		t.Errorf("exit %d:\n%s", code, stderr3)
	}
}

func TestReportMissing(t *testing.T) {
	var b strings.Builder
	reportMissing(&b, nil, false)
	if b.Len() != 0 {
		t.Errorf("nothing missing gave %q", b.String())
	}
	reportMissing(&b, []rune{0x4e2d}, false)
	if got := b.String(); got != "repolapse: 1 different character has no glyph and is drawn as an empty box (U+4E2D); --font FILE names a font that has it, such as one with Chinese, Japanese or Korean\n" {
		t.Errorf("one: %q", got)
	}
	b.Reset()
	reportMissing(&b, []rune("abcdefgh"), true)
	if got := b.String(); !strings.Contains(got, "8 different characters") || !strings.Contains(got, "U+0061 U+0062 U+0063 U+0064 U+0065 …") || strings.Count(got, "\n") != 1 {
		t.Errorf("many: %q", got)
	}
}

func TestADamagedFontGivesAnErrorOrAPicture(t *testing.T) {
	src := historyFile(t, recordHistory(4, 80))
	dir := t.TempDir()
	for i, cut := range []int{0, 5, 100, 1200, 30000, len(goregular.TTF) - 10} {
		font := filepath.Join(dir, "f.ttf")
		if err := os.WriteFile(font, goregular.TTF[:cut], 0o644); err != nil {
			t.Fatal(err)
		}
		_, stderr, code := terminal(t, "-o", filepath.Join(dir, "o.gif"), "--duration", "1", "--fps", "2", "--font", font, src)
		if code != 0 && code != 1 {
			t.Errorf("case %d: exit %d: %s", i, code, stderr)
		}
	}
}
