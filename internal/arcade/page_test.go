package arcade

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"math/rand"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ctaverna/repolapse/internal/history"
)

func pageOf(t *testing.T, h *history.History, name, view string) string {
	t.Helper()
	d, err := Build(h, name, autoLength)
	if err != nil {
		t.Fatal(err)
	}
	var page bytes.Buffer
	if err := WritePage(&page, d, view); err != nil {
		t.Fatal(err)
	}
	return page.String()
}

// between gives the text between two markers.
func between(t *testing.T, s, from, to string) string {
	t.Helper()
	i := strings.Index(s, from)
	if i < 0 {
		t.Fatalf("no %q in the page", from)
	}
	rest := s[i+len(from):]
	j := strings.Index(rest, to)
	if j < 0 {
		t.Fatalf("no %q after %q", to, from)
	}
	return rest[:j]
}

func TestThePolicyForbidsEverythingButItsOwnScriptAndStyle(t *testing.T) {
	page := pageOf(t, invented(), "demo", StyleAuthors)
	policy := between(t, page, `http-equiv="Content-Security-Policy" content="`, `"`)
	policy = strings.NewReplacer("&#39;", "'", "&#43;", "+").Replace(policy)
	script := between(t, page, "<script>", "</script>")
	style := between(t, page, "<style>", "</style>")
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	want := "default-src 'none'; script-src " + hash(script) + "; style-src " + hash(style) + "; font-src data:"
	if policy != want {
		t.Errorf("policy %q, want %q", policy, want)
	}
	for _, not := range []string{"connect-src", "img-src", "unsafe-inline", "unsafe-eval"} {
		if strings.Contains(policy, not) {
			t.Errorf("the policy holds %s", not)
		}
	}
	// One script that runs, one that is data, one style: nothing else is loaded.
	if n := strings.Count(page, "<script"); n != 2 {
		t.Errorf("%d script elements, want 2", n)
	}
	if strings.Count(page, "<style") != 1 || strings.Contains(page, "<link") || strings.Contains(page, "<img") || strings.Contains(page, "<iframe") {
		t.Error("the page loads something")
	}
	if strings.Contains(page, "\r") {
		t.Error("the page has a carriage return: its hashes would not match what a browser reads")
	}
}

func TestThePageMakesNoRequest(t *testing.T) {
	page := pageOf(t, invented(), "demo", StyleAuthors)
	script := between(t, page, "<script>", "</script>")
	style := between(t, page, "<style>", "</style>")
	for _, not := range []string{"fetch(", "XMLHttpRequest", "WebSocket", "sendBeacon", "importScripts", "new Worker", "EventSource", "eval(", "new Function", "innerHTML", "document.write", "Math.random", "Date.now", "performance.now", "new Date()"} {
		if strings.Contains(script, not) {
			t.Errorf("the scripts use %s", not)
		}
	}
	if regexp.MustCompile(`https?://`).MatchString(script) {
		t.Error("the scripts hold an address")
	}
	// The style asks for nothing but the font, as data.
	for _, u := range regexp.MustCompile(`url\(([^)]*)\)`).FindAllStringSubmatch(style, -1) {
		if !strings.HasPrefix(u[1], "data:font/woff2;base64,") {
			t.Errorf("the style loads %.40s", u[1])
		}
	}
	if strings.Count(style, "@font-face") != 2 {
		t.Errorf("%d font faces, want 2 (latin and latin-ext)", strings.Count(style, "@font-face"))
	}
}

func TestThePageHoldsTheLicenceOfTheFont(t *testing.T) {
	page := pageOf(t, invented(), "demo", StyleAuthors)
	for _, want := range []string{"SIL OPEN FONT LICENSE Version 1.1", "Jersey 15", "Soft Type Project"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

// What a history holds can only be text: the data is base64, so no name can close an element, and the title is escaped.
func TestAHostileHistoryCannotBreakThePage(t *testing.T) {
	h := &history.History{Commits: []history.Commit{{
		Author: "</script><script>alert(1)</script>", CTime: 5, Subject: "<img src=x onerror=alert(2)>--><!--",
		Changes: added(`"><svg onload=alert(3)>.go`, "</style>.css"),
	}}}
	page := pageOf(t, h, "</title><script>alert(4)</script>", StyleSediments)
	if n := strings.Count(page, "<script"); n != 2 {
		t.Errorf("%d script elements", n)
	}
	outside := strings.Replace(page, between(t, page, "<title>", "</title>"), "", 1)
	// The icons of the bar are inline SVG of the page itself: what a name could add is a handler or a script.
	for _, bad := range []string{"alert(", "<img", "onerror", "onload"} {
		if strings.Contains(outside, bad) {
			t.Errorf("the page holds %q outside the data", bad)
		}
	}
	title := between(t, page, "<title>", "</title>")
	if strings.Contains(title, "<") {
		t.Errorf("title %q", title)
	}
	// And the data still has the names, whole.
	d := decodeData(t, between(t, page, `id="arcade-data">`, "</script>"))
	if d.People[0] != "</script><script>alert(1)</script>" || d.Name != "</title><script>alert(4)</script>" {
		t.Errorf("people %q, name %q", d.People, d.Name)
	}
}

func decodeData(t *testing.T, encoded string) *Data {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if zr.Name != "" || !zr.ModTime.IsZero() && zr.ModTime.Unix() != 0 {
		t.Errorf("the gzip has a name %q or a time %v", zr.Name, zr.ModTime)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	var d Data
	if err := json.Unmarshal(plain, &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func TestThePageHoldsTheViewToStartWith(t *testing.T) {
	for _, view := range []string{StyleAuthors, StyleSediments} {
		if page := pageOf(t, invented(), "demo", view); !strings.Contains(page, `data-view="`+view+`"`) {
			t.Errorf("the page does not start with %s", view)
		}
	}
	if err := WritePage(io.Discard, &Data{}, "skyline"); err == nil {
		t.Error("a view of the terminal was taken")
	}
}

func TestIsPageKnowsThePages(t *testing.T) {
	if !IsPage(strings.NewReader(pageOf(t, invented(), "demo", StyleAuthors))) {
		t.Error("a page is not known")
	}
	for _, other := range []string{"", "<!doctype html><title>mine</title>", strings.Repeat(" ", 600) + pageMark} {
		if IsPage(strings.NewReader(other)) {
			t.Errorf("%.40q is taken for a page", other)
		}
	}
}

func TestTheSamePageTwiceAndLineEnds(t *testing.T) {
	h := randomHistory(rand.New(rand.NewSource(3)))
	first := pageOf(t, h, "same", StyleAuthors)
	if second := pageOf(t, h, "same", StyleAuthors); first != second {
		t.Error("two pages differ")
	}
	if got := lineFeeds("a\r\nb\rc\n"); got != "a\nb\nc\n" {
		t.Errorf("lineFeeds gave %q", got)
	}
}

func TestPagesOfRandomHistoriesAreBuilt(t *testing.T) {
	for seed := int64(100); seed < 115; seed++ {
		page := pageOf(t, randomHistory(rand.New(rand.NewSource(seed))), "random", StyleAuthors)
		if len(page) < 50_000 || len(page) > 1<<20 {
			t.Errorf("seed %d: a page of %d bytes", seed, len(page))
		}
	}
}

// FuzzPage builds pages from random histories.
func FuzzPage(f *testing.F) {
	for _, seed := range []int64{0, 1, 2, 3} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed int64) {
		h := randomHistory(rand.New(rand.NewSource(seed)))
		d, err := Build(h, "fuzz", autoLength)
		if err != nil {
			t.Fatal(err)
		}
		var page bytes.Buffer
		if err := WritePage(&page, d, StyleSediments); err != nil {
			t.Fatal(err)
		}
		if strings.Count(page.String(), "<script") != 2 {
			t.Fatal("a name got out of its place")
		}
	})
}

// crlfCopy is a copy of the files of a folder, with the text files written with "\r\n" as a checkout on Windows may.
func crlfCopy(t *testing.T, from fs.FS) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(from, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(from, path)
		if err != nil {
			return err
		}
		switch filepath.Ext(path) {
		case ".html", ".css", ".js", ".txt", ".mjs", ".json":
			// Line feeds first: on Windows the files may have "\r\n" already.
			b = []byte(strings.ReplaceAll(lineFeeds(string(b)), "\n", "\r\n"))
		}
		out[path] = &fstest.MapFile{Data: b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Every text file of the page, and the lists of words, may have "\r\n" line ends: the page and its data are the same.
func TestACheckoutWithWindowsLineEndsGivesTheSamePage(t *testing.T) {
	h := invented()
	want := pageOf(t, h, "demo", StyleSediments)
	oldAssets, oldWords := assets, wordFiles
	t.Cleanup(func() { assets, wordFiles = oldAssets, oldWords })
	assets, wordFiles = crlfCopy(t, embeddedAssets), crlfCopy(t, embeddedWords)
	for name, fsys := range map[string]fs.FS{"page/index.html": assets, "stopwords_en.txt": wordFiles} {
		if b, _ := fs.ReadFile(fsys, name); !strings.Contains(string(b), "\r\n") {
			t.Fatalf("the copy of %s has no carriage return: the test shows nothing", name)
		}
	}
	if got := pageOf(t, h, "demo", StyleSediments); got != want {
		t.Error("a checkout with Windows line ends gives another page")
	}
}

// A page that is framed tells its host the options and the end, and does so with postMessage only: the
// policy has no connect-src and the page still asks for nothing.
func TestTheFramedPageTellsItsHostWithPostMessage(t *testing.T) {
	page := pageOf(t, invented(), "demo", StyleAuthors)
	script := between(t, page, "<script>", "</script>")
	for _, want := range []string{"window.parent.postMessage(message, '*')", "'repolapse-options'", "'repolapse-ended'", "window.parent !== window"} {
		if !strings.Contains(script, want) {
			t.Errorf("the scripts do not hold %s", want)
		}
	}
	if n := strings.Count(script, "postMessage("); n != 1 {
		t.Errorf("%d calls of postMessage, want 1: the one way to tell the host", n)
	}
	if strings.Contains(page, "frame-ancestors") {
		t.Error("the page limits who may frame it")
	}
}
