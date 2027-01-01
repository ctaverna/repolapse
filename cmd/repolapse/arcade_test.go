package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

// standIn replaces the browser by a function that notes the paths it is given. The tests never open a real browser.
func standIn(t *testing.T, err error) *[]string {
	t.Helper()
	var opened []string
	old := startBrowser
	startBrowser = func(path string) error {
		opened = append(opened, path)
		return err
	}
	t.Cleanup(func() { startBrowser = old })
	return &opened
}

// pageHistory writes a small history with invented names.
func pageHistory(t *testing.T) string {
	t.Helper()
	h := &history.History{Repo: "demo"}
	for i, author := range []string{"Ada Example", "Bo Sample", "Ada Example", "Cy Specimen", "Bo Sample", "Ada Example"} {
		h.Commits = append(h.Commits, history.Commit{
			Author: author, CTime: 1_500_000_000 + int64(i)*86400*9, Short: fmt.Sprintf("a%06d", i), Date: "2017-07-14", TZ: "Z", Subject: "work on the parser " + author,
			Changes: []history.Change{{Status: 'A', Path: "src/file" + string(rune('a'+i)) + ".go"}},
		})
	}
	path := filepath.Join(t.TempDir(), "demo.json")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := histfile.Encode(f, h, histfile.Meta{Name: "demo"}, false); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestArcadeWritesThePageToTheFileAndOpensIt(t *testing.T) {
	opened := standIn(t, nil)
	out := filepath.Join(t.TempDir(), "page.HTML")
	code, stdout, stderr := runCmd("arcade", "-o", out, pageHistory(t))
	if code != 0 || stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	page, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Content-Security-Policy", `data-view="authors"`, "<title>repolapse arcade: demo</title>"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if len(*opened) != 1 || (*opened)[0] != out {
		t.Errorf("the browser was asked to open %v, want %s", *opened, out)
	}
	if !strings.Contains(stderr, "wrote "+out) {
		t.Errorf("stderr %q", stderr)
	}
	// The temporary file is gone, and the same input gives the same bytes.
	if names, _ := filepath.Glob(filepath.Join(filepath.Dir(out), ".repolapse-*")); len(names) != 0 {
		t.Errorf("left behind: %v", names)
	}
	again := filepath.Join(filepath.Dir(out), "again.htm")
	if code, _, stderr := runCmd("arcade", "-o", again, pageHistory(t)); code != 0 {
		t.Fatalf("second run: exit %d %s", code, stderr)
	}
	second, _ := os.ReadFile(again)
	if !bytes.Equal(page, second) {
		t.Error("two runs gave other bytes")
	}
}

func TestArcadeStartsWithTheViewAskedFor(t *testing.T) {
	standIn(t, nil)
	out := filepath.Join(t.TempDir(), "page.html")
	if code, _, stderr := runCmd("arcade", "--style", "Sediments", "-o", out, pageHistory(t)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	page, _ := os.ReadFile(out)
	if !strings.Contains(string(page), `data-view="sediments"`) {
		t.Error("the page does not start with the sediments")
	}
}

func TestArcadeRefusesWhatIsNotAPage(t *testing.T) {
	standIn(t, nil)
	dir := t.TempDir()
	file := pageHistory(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-o", "-"}, ".html, .htm, .mp4, .gif or .png"},
		{[]string{"-o", filepath.Join(dir, "x.txt")}, ".html, .htm, .mp4, .gif or .png"},
		{[]string{"-o", filepath.Join(dir, "x")}, ".html, .htm, .mp4, .gif or .png"},
		{[]string{"--style", "skyline"}, "repolapse terminal"},
		{[]string{"--style", "nothing"}, "authors or sediments"},
		{[]string{"--duration", "9"}, "--duration"},
		{[]string{"--duration", "soon"}, "--duration"},
		{[]string{"--only", "["}, "--only"},
	} {
		code, stdout, stderr := runCmd(append([]string{"arcade"}, append(c.args, file)...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want 2 and %q", c.args, code, stdout, stderr, c.want)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("files made by a refused command: %v", entries)
	}
}

func TestTheTerminalRefusesTheViewsOfTheArcade(t *testing.T) {
	code, _, stderr := runCmd("terminal", "--style", "authors", pageHistory(t))
	if code != 2 || !strings.Contains(stderr, "repolapse arcade") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestArcadeDoesNotTakeTheOptionsOfTheTerminal(t *testing.T) {
	standIn(t, nil)
	file := pageHistory(t)
	for _, option := range [][]string{{"--pace", "auto"}, {"--fps", "12"}, {"--color", "none"}, {"--plain"}, {"--size", "720p"}} {
		code, stdout, _ := runCmd(append([]string{"arcade", file}, option...)...)
		if code != 2 || stdout != "" {
			t.Errorf("%v: exit %d, stdout %q", option, code, stdout)
		}
	}
}

func TestArcadeWritesInTheCurrentFolderAndOpensTheBrowser(t *testing.T) {
	opened := standIn(t, nil)
	first, second := pageHistory(t), pageHistory(t)
	dir := t.TempDir()
	t.Chdir(dir)
	// The second run replaces the page of the first.
	for i, args := range [][]string{{first}, {"--style", "sediments", second}} {
		code, stdout, stderr := runCmd(append([]string{"arcade"}, args...)...)
		if code != 0 || stdout != "" || !strings.Contains(stderr, "wrote "+arcadeFile+", ") || strings.Contains(stderr, "Git repository") {
			t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
		if len(*opened) != i+1 || !filepath.IsAbs((*opened)[i]) || filepath.Base((*opened)[i]) != arcadeFile {
			t.Fatalf("the browser was asked to open %v", *opened)
		}
	}
	page, err := os.ReadFile(arcadeFile)
	if err != nil || !strings.Contains(string(page), `data-view="sediments"`) {
		t.Errorf("the page was not replaced (%v)", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the folder holds %v, want the page alone", entries)
	}
}

func TestArcadeDoesNotReplaceAFileThatIsNotItsOwn(t *testing.T) {
	opened := standIn(t, nil)
	file := pageHistory(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile(arcadeFile, []byte("my notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runCmd("arcade", file)
	if code != 1 || !strings.Contains(stderr, "not made by repolapse arcade") || !strings.Contains(stderr, "-o FILE.html") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(arcadeFile); string(got) != "my notes" || len(*opened) != 0 {
		t.Errorf("the file is %.40q, opened %v", got, *opened)
	}
	// A name given with -o is replaced, whatever it holds.
	if code, _, stderr := runCmd("arcade", "-o", arcadeFile, file); code != 0 {
		t.Errorf("with -o: exit %d, stderr %q", code, stderr)
	}
}

func TestArcadeWarnsInARepositoryThatDoesNotIgnoreThePage(t *testing.T) {
	standIn(t, nil)
	file := pageHistory(t)
	r := testrepo.New(t)
	t.Chdir(r.Dir)
	const warning = "take care not to commit it"
	if code, _, stderr := runCmd("arcade", file); code != 0 || !strings.Contains(stderr, warning) {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	r.Write(".gitignore", arcadeFile+"\n")
	if code, _, stderr := runCmd("arcade", file); code != 0 || strings.Contains(stderr, warning) {
		t.Errorf("ignored: exit %d, stderr %q", code, stderr)
	}
}

func TestArcadeNoOpen(t *testing.T) {
	opened := standIn(t, nil)
	file := pageHistory(t)
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"--no-open", file}, {"--no-open", "-o", "mine.html", file}} {
		if code, _, stderr := runCmd(append([]string{"arcade"}, args...)...); code != 0 || !strings.Contains(stderr, "wrote ") {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
	if len(*opened) != 0 {
		t.Errorf("the browser was asked to open %v", *opened)
	}
	code, _, stderr := runCmd("arcade", "--no-open", "-o", "mine.png", file)
	if code != 2 || !strings.Contains(stderr, "--no-open works only without -o or with -o FILE.html") {
		t.Errorf("with a picture: exit %d, stderr %q", code, stderr)
	}
}

func TestArcadeSaysWhenNoBrowserCanBeStarted(t *testing.T) {
	opened := standIn(t, errors.New("no browser here"))
	file := pageHistory(t)
	t.Chdir(t.TempDir())
	code, _, stderr := runCmd("arcade", file)
	if code != 0 || len(*opened) != 1 || !strings.Contains(stderr, "no browser could be started") || !strings.Contains(stderr, "by hand: "+arcadeFile) {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestArcadeKeepsAnExistingFileAfterAnError(t *testing.T) {
	standIn(t, nil)
	dir := t.TempDir()
	out := filepath.Join(dir, "page.html")
	if err := os.WriteFile(out, []byte("old page"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "nothing.json")
	if code, _, _ := runCmd("arcade", "-o", out, missing); code != 1 {
		t.Errorf("a missing history gave exit %d, want 1", code)
	}
	if got, _ := os.ReadFile(out); string(got) != "old page" {
		t.Errorf("the file is %q after an error", got)
	}
	if code, _, _ := runCmd("arcade", "-o", filepath.Join(dir, "no-folder", "page.html"), pageHistory(t)); code != 1 {
		t.Errorf("a folder that does not exist gave exit %d, want 1", code)
	}
	// Ctrl+C: exit 130, nothing written, the old file as it was.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	code := arcadeWith(func() (context.Context, context.CancelFunc) { return ctx, func() {} }, []string{"-o", out, pageHistory(t)}, &stdout, &stderr)
	if code != exitInterrupted || stdout.Len() != 0 {
		t.Errorf("interrupted: exit %d, stdout %q", code, stdout.String())
	}
	if got, _ := os.ReadFile(out); string(got) != "old page" {
		t.Errorf("the file is %q after Ctrl+C", got)
	}
	if names, _ := filepath.Glob(filepath.Join(dir, ".repolapse-*")); len(names) != 0 {
		t.Errorf("left behind: %v", names)
	}
	// Complete: the page replaces it.
	if code, _, stderr := runCmd("arcade", "-o", out, pageHistory(t)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got, _ := os.ReadFile(out); !strings.HasPrefix(string(got), "<!doctype html>") {
		t.Errorf("the file was not replaced: %.40q", got)
	}
}

func TestBrowserCommandOfEachSystem(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "open", "windows": "rundll32", "linux": "xdg-open", "freebsd": "xdg-open"} {
		if name, args := browserCommand(goos, "/x/p.html"); name != want || args[len(args)-1] != "/x/p.html" {
			t.Errorf("%s: %s %v", goos, name, args)
		}
	}
}

func TestArcadeHelp(t *testing.T) {
	code, out, errOut := runCmd("arcade", "-h")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"usage: repolapse arcade", "--duration", "--style", "-o", "--no-open", arcadeFile, "names of authors and files", "export --anonymize", "--clone-timeout"} {
		if !strings.Contains(out, want) {
			t.Errorf("the help lacks %q", want)
		}
	}
	for _, want := range []string{"--highlight", "--hud", "--scenery", "header, names, words, legend, ticker, map", "lights, particles"} {
		if !strings.Contains(out, want) {
			t.Errorf("the help lacks %q", want)
		}
	}
	for _, not := range []string{"--pace", "--fps", "--plain"} {
		if strings.Contains(out, not) {
			t.Errorf("the help holds %q", not)
		}
	}
}

func TestArcadeHighlight(t *testing.T) {
	standIn(t, nil)
	file := pageHistory(t)
	out := filepath.Join(t.TempDir(), "page.html")
	// Any case, spaces around: the same author as in the replay.
	for _, name := range []string{"Bo Sample", "bo sample", "  BO SAMPLE "} {
		if code, _, stderr := runCmd("arcade", "--highlight", name, "-o", out, file); code != 0 {
			t.Errorf("%q: exit %d: %s", name, code, stderr)
		}
	}
	// An unknown name: exit 1 and the message of the replay, and no file.
	_ = os.Remove(out)
	code, stdout, stderr := runCmd("arcade", "--highlight", "Nobody Here", "-o", out, file)
	_, _, replayErr := runCmd("terminal", "--plain", "--highlight", "Nobody Here", file)
	if code != 1 || stdout != "" || !strings.Contains(stderr, `no author named "Nobody Here"`) || !strings.Contains(replayErr, `no author named "Nobody Here"`) {
		t.Errorf("exit %d, stderr %q, replay %q", code, stderr, replayErr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a file was written for an unknown name")
	}
}

// hiddenOf makes a page with the options and gives the parts that it starts without.
func hiddenOf(t *testing.T, options ...string) []string {
	t.Helper()
	standIn(t, nil)
	out := filepath.Join(t.TempDir(), "page.html")
	code, _, stderr := runCmd(append(append([]string{"arcade"}, options...), "-o", out, pageHistory(t))...)
	if code != 0 {
		t.Fatalf("%v: exit %d, stderr %q", options, code, stderr)
	}
	page, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	const open = `<script type="text/plain" id="arcade-data">`
	text := string(page)
	start := strings.Index(text, open)
	if start < 0 {
		t.Fatal("the page has no data")
	}
	text = text[start+len(open):]
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text[:strings.Index(text, "</script>")]))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	var data struct{ Hidden []string }
	if err := json.Unmarshal(plain, &data); err != nil {
		t.Fatal(err)
	}
	return data.Hidden
}

func TestArcadeHudAndSceneryChooseWhatThePageStartsWith(t *testing.T) {
	for _, c := range []struct {
		options []string
		want    string
	}{
		{nil, "[]"},
		{[]string{"--hud", "all", "--scenery", "all"}, "[]"},
		{[]string{"--hud", "none"}, "[header names words legend ticker map]"},
		{[]string{"--hud", "Header, WORDS"}, "[names legend ticker map]"},
		{[]string{"--scenery", "none"}, "[lights particles]"},
		{[]string{"--scenery", "lights", "--hud", "map"}, "[header names words legend ticker particles]"},
	} {
		if got := fmt.Sprint(hiddenOf(t, c.options...)); got != c.want {
			t.Errorf("%v: hidden %s, want %s", c.options, got, c.want)
		}
	}
}

func TestArcadeRefusesAnUnknownPart(t *testing.T) {
	standIn(t, nil)
	file := pageHistory(t)
	for _, c := range []struct{ option, value, want string }{
		{"--hud", "board", `unknown panel "board": use all, none, header, names, words, legend, ticker, map`},
		{"--hud", "header,board", `unknown panel "board"`},
		{"--scenery", "fog", `unknown scenery "fog": use all, none, lights, particles`},
	} {
		code, stdout, stderr := runCmd("arcade", c.option, c.value, file)
		if code != 2 || stdout != "" || !strings.Contains(stderr, c.want) {
			t.Errorf("%s %s: exit %d, stdout %q, stderr %q", c.option, c.value, code, stdout, stderr)
		}
	}
}
