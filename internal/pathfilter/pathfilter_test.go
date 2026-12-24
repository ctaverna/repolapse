package pathfilter

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		name, pattern string
		yes, no       []string
	}{
		{"a name matches at any depth", "vendor",
			[]string{"vendor", "vendor/a.go", "x/vendor", "x/y/vendor/z/a.go"},
			[]string{"vendors/a.go", "my-vendor", "x/vendor.go"}},
		{"a star stays in its segment", "*.pb.go",
			[]string{"a.pb.go", "x/y/a.pb.go", ".pb.go", "gen.pb.go/x"},
			[]string{"a.go", "a.pb.go.txt", "pb.go"}},
		{"a slash anchors at the root", "src/gen",
			[]string{"src/gen", "src/gen/a.go", "src/gen/b/c.go"},
			[]string{"x/src/gen/a.go", "src/general", "src", "gen"}},
		{"a leading slash changes nothing before another", "/src/gen",
			[]string{"src/gen", "src/gen/a.go"}, []string{"x/src/gen"}},
		{"a leading slash anchors a name", "/vendor",
			[]string{"vendor", "vendor/a.go"}, []string{"x/vendor/a.go"}},
		{"a trailing slash is for directories, at any depth", "vendor/",
			[]string{"vendor/a.go", "x/vendor/y/a.go"}, []string{"vendor", "x/vendor", "vendors/a"}},
		{"a trailing slash on an anchored pattern", "src/gen/",
			[]string{"src/gen/a.go"}, []string{"src/gen", "x/src/gen/a.go"}},
		{"a leading and a trailing slash", "/vendor/",
			[]string{"vendor/a.go"}, []string{"vendor", "x/vendor/a.go"}},
		{"a star does not cross a slash", "src/*/x.go",
			[]string{"src/a/x.go"}, []string{"src/x.go", "src/a/b/x.go"}},
		{"a star may match nothing", "a*b", []string{"ab", "axxb", "aab", "abab"}, []string{"a", "abc", "a/b"}},
		{"many stars", "a*b*c", []string{"abc", "abbcc", "a-b-c-b-c"}, []string{"acb", "ab"}},
		{"a question mark is one character", "a?c", []string{"abc", "aèc", "a?c"}, []string{"ac", "abbc", "a/c"}},
		{"a set", "[abc].go", []string{"a.go", "c.go"}, []string{"d.go", "ab.go", ".go"}},
		{"a range", "[a-c]1", []string{"a1", "b1", "c1"}, []string{"d1", "-1", "A1"}},
		{"a range of letters with accents", "[à-ü]", []string{"è"}, []string{"e"}},
		{"a set that is not, as path.Match writes it", "[^a-c]1", []string{"d1", "-1"}, []string{"a1", "1"}},
		{"a set that is not, as Git writes it", "[!a-c]1", []string{"d1", "!1"}, []string{"a1"}},
		{"a bracket first in a set", "[]a]", []string{"]", "a"}, []string{"[", "[]a]"}},
		{"a dash last in a set", "[a-]", []string{"a", "-"}, []string{"b"}},
		{"an escape in a set", `[\]\-]`, []string{"]", "-"}, []string{`\`}},
		{"a range backwards is empty", "[c-a]", nil, []string{"a", "b", "c"}},
		{"an escaped star", `\*.go`, []string{"*.go"}, []string{"a.go", `\*.go`}},
		{"an escaped bracket", `\[a]`, []string{"[a]"}, []string{"a"}},
		{"an escaped letter is the letter", `\a`, []string{"a"}, []string{`\a`}},
		{"an escaped backslash", `a\\b`, []string{`a\b`}, []string{"ab", "a/b"}},
		{"an escaped slash is a slash", `a\/b`, []string{"a/b", "a/b/c"}, []string{"x/a/b"}},
		{"any depth, first", "**/testdata",
			[]string{"testdata", "testdata/a", "x/testdata", "x/y/testdata/a"}, []string{"x/testdata2"}},
		{"any depth, in the middle", "a/**/b",
			[]string{"a/b", "a/x/b", "a/x/y/b/c", "a/b/x"}, []string{"a", "a/x", "x/a/b", "a/bb"}},
		{"any depth, last", "src/**", []string{"src/a", "src/a/b"}, []string{"x/src/a", "srcs"}},
		{"any depth, twice", "**/a/**/b", []string{"a/b", "x/a/y/b", "a/a/b"}, []string{"b/a", "a"}},
		{"any depth goes back to the last", "**/a/b/c", []string{"a/b/a/b/c", "a/a/b/c"}, []string{"a/b/a/c"}},
		{"any depth alone", "**", []string{"a", "a/b"}, nil},
		{"two stars inside a name are one", "a**b", []string{"ab", "axb"}, []string{"a/b"}},
		{"case counts", "README", []string{"README"}, []string{"readme", "Readme"}},
		{"a hidden file is a file", "*", []string{".env", "a/.env"}, nil},
		{"bytes that are not UTF-8", "a\xff", []string{"a\xff"}, []string{"a\xfe", "a\uFFFD"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := compile(tc.pattern)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range tc.yes {
				if !p.match(s) {
					t.Errorf("%q does not match %q", tc.pattern, s)
				}
			}
			for _, s := range tc.no {
				if p.match(s) {
					t.Errorf("%q matches %q", tc.pattern, s)
				}
			}
		})
	}
}

func TestRefusedPatterns(t *testing.T) {
	for in, want := range map[string]error{
		"":                                  ErrEmpty,
		"/":                                 ErrEmpty,
		"//":                                ErrEmpty,
		"a//b":                              ErrEmptySegment,
		"[":                                 ErrUnclosedSet,
		"[]":                                ErrUnclosedSet,
		"[a":                                ErrUnclosedSet,
		"[a-":                               ErrUnclosedSet,
		"[!":                                ErrUnclosedSet,
		`[a\]`:                              ErrUnclosedSet,
		"[a/b]":                             ErrUnclosedSet,
		`a\`:                                ErrBackslash,
		`a\\\`:                              ErrBackslash,
		`[a\`:                               ErrBackslash,
		strings.Repeat("a/", 40) + "b":      ErrTooLong,
		strings.Repeat("a/", maxSegments+1): ErrTooLong,
	} {
		_, err := Compile([]string{"ok"}, []string{in})
		var pe *PatternError
		if !errors.Is(err, want) || !errors.As(err, &pe) || pe.List != "exclude" || pe.Pattern != in {
			t.Errorf("%q: error %v, want %v", in, err, want)
		}
	}
	if _, err := compile(strings.Repeat("a/", maxSegments-1) + "a"); err != nil {
		t.Errorf("a pattern of %d parts: %v", maxSegments, err)
	}
	_, err := Compile([]string{"["}, nil)
	if want := `only "[": unclosed [`; err == nil || err.Error() != want {
		t.Errorf("message %v, want %s", err, want)
	}
}

func TestSelected(t *testing.T) {
	for _, tc := range []struct {
		only, exclude []string
		path          string
		want          bool
	}{
		{nil, nil, "a", true},
		{nil, []string{"vendor"}, "src/a.go", true},
		{nil, []string{"vendor"}, "vendor/a.go", false},
		{nil, []string{"vendor", "*.md"}, "x/a.md", false},
		{[]string{"src"}, nil, "src/a.go", true},
		{[]string{"src"}, nil, "doc/a.md", false},
		{[]string{"src", "doc"}, nil, "doc/a.md", true},
		{[]string{"src"}, []string{"gen"}, "src/gen/a.go", false},
		{[]string{"src/gen"}, []string{"src"}, "src/gen/a.go", false},
	} {
		f, err := Compile(tc.only, tc.exclude)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Selected(tc.path); got != tc.want {
			t.Errorf("only %q, exclude %q: Selected(%q) = %v", tc.only, tc.exclude, tc.path, got)
		}
	}
}

// Patterns made to go back as often as they can take no time to speak of.
func TestHostilePatternsAreFast(t *testing.T) {
	deep := strings.Repeat("a/", 2000) + "a"
	long := strings.Repeat("a", 4000)
	start := time.Now()
	for _, tc := range []struct{ pattern, path string }{
		{"**/**/**/x", deep},
		{strings.Repeat("**/a/", 15) + "x", deep},
		{strings.Repeat("*a", 200) + "x", long},
	} {
		p, err := compile(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if p.match(tc.path) {
			t.Errorf("%.20q matches", tc.pattern)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
}

func FuzzFilter(f *testing.F) {
	for _, s := range [][2]string{
		{"vendor", "x/vendor/a"}, {"**/a/**/b", "a/x/b"}, {"[!a-c]?*", "dxy"}, {`\[a]/`, "[a]/b"},
		{"a\xff", "a\xff"}, {"[", ""}, {`\`, "a"}, {"**/**/**/x", "a/a/a/a"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, path string) {
		if len(pattern) > 300 || len(path) > 300 {
			return
		}
		flt, err := Compile([]string{pattern}, nil)
		if err != nil {
			return
		}
		got := flt.Selected(path)
		// What is matched is matched with everything under it.
		if got && !flt.Selected(path+"/below") {
			t.Errorf("%q matches %q but nothing under it", pattern, path)
		}
		// The answer depends on the path alone, not on what is next to it in memory.
		if around := "x/" + path + "/x"; flt.Selected(around[2:len(around)-2]) != got {
			t.Errorf("%q on %q: the answer changed", pattern, path)
		}
		not, err := Compile(nil, []string{pattern})
		if err != nil || not.Selected(path) == got {
			t.Errorf("%q on %q: exclude is not the opposite of only", pattern, path)
		}
	})
}
