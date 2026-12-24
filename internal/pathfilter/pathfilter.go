// Package pathfilter selects paths of a repository by patterns that look
// like those of .gitignore.
//
// A path is what Git gives: "/" separated and relative to the root of the
// repository. In a pattern, "*" is any run of characters but "/", "?" one
// character but "/", "[a-z]" one character of a set ("[!a-z]" or "[^a-z]" one
// that is not in it), a segment "**" zero or more directories, and a
// backslash takes the next character as it is. A pattern without "/" matches
// at any depth; one with a "/" starts at the root. A "/" at the end does not
// count for that: it means that only a directory matches. A pattern that
// matches a directory matches everything under it.
package pathfilter

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// maxSegments is the largest number of "/" separated parts of a pattern.
const maxSegments = 32

// Why a pattern is refused.
var (
	ErrEmpty        = errors.New("empty pattern")
	ErrEmptySegment = errors.New("nothing between two /")
	ErrUnclosedSet  = errors.New("unclosed [")
	ErrBackslash    = errors.New(`nothing after the last \`)
	ErrTooLong      = fmt.Errorf("more than %d parts", maxSegments)
)

// PatternError is a pattern that was refused.
type PatternError struct {
	// List is the list the pattern is in: "only" or "exclude".
	List    string
	Pattern string
	Err     error
}

func (e *PatternError) Error() string { return fmt.Sprintf("%s %q: %v", e.List, e.Pattern, e.Err) }

func (e *PatternError) Unwrap() error { return e.Err }

// Filter tells which paths are kept. A nil Filter keeps them all.
type Filter struct {
	only, exclude []pattern
}

// Compile reads the two lists of patterns. It returns nil, the filter that
// keeps everything, when both are empty. An error is a *PatternError.
func Compile(only, exclude []string) (*Filter, error) {
	if len(only) == 0 && len(exclude) == 0 {
		return nil, nil
	}
	f := &Filter{}
	for _, l := range []struct {
		name string
		in   []string
		out  *[]pattern
	}{{"only", only, &f.only}, {"exclude", exclude, &f.exclude}} {
		for _, s := range l.in {
			p, err := compile(s)
			if err != nil {
				return nil, &PatternError{List: l.name, Pattern: s, Err: err}
			}
			*l.out = append(*l.out, p)
		}
	}
	return f, nil
}

// Selected tells whether a path is kept: it matches one of the "only"
// patterns, or there is none, and it matches no "exclude" pattern.
func (f *Filter) Selected(path string) bool {
	if f == nil {
		return true
	}
	return (len(f.only) == 0 || matchAny(f.only, path)) && !matchAny(f.exclude, path)
}

func matchAny(ps []pattern, path string) bool {
	for _, p := range ps {
		if p.match(path) {
			return true
		}
	}
	return false
}

// pattern is a compiled pattern: one segment for each directory level.
type pattern []segment

// segment matches one name of a path or, when anyDepth is set, zero or more.
type segment struct {
	anyDepth bool
	glob     []token
}

type tokenKind uint8

const (
	char tokenKind = iota // one given character
	one                   // ?
	star                  // *
	set                   // [...]
)

type token struct {
	kind   tokenKind
	char   rune
	negate bool
	ranges []runeRange
}

type runeRange struct{ lo, hi rune }

func compile(s string) (pattern, error) {
	if s == "" {
		return nil, ErrEmpty
	}
	parts, err := split(s)
	if err != nil {
		return nil, err
	}
	// "vendor/" is the directory called vendor.
	dirOnly := len(parts) > 1 && parts[len(parts)-1] == ""
	if dirOnly {
		parts = parts[:len(parts)-1]
	}
	anchored := len(parts) > 1
	if anchored && parts[0] == "" {
		parts = parts[1:]
	}
	if len(parts) == 1 && parts[0] == "" {
		return nil, ErrEmpty // only slashes
	}
	if len(parts) > maxSegments {
		return nil, ErrTooLong
	}

	var p pattern
	if !anchored {
		p = append(p, segment{anyDepth: true})
	}
	for _, part := range parts {
		switch part {
		case "":
			return nil, ErrEmptySegment
		case "**":
			p = append(p, segment{anyDepth: true})
		default:
			g, err := compileGlob(part)
			if err != nil {
				return nil, err
			}
			p = append(p, segment{glob: g})
		}
	}
	// What matches a directory matches every path under it. For a pattern
	// that is only for directories, there must be something under it.
	if dirOnly {
		p = append(p, segment{glob: []token{{kind: star}}})
	}
	return append(p, segment{anyDepth: true}), nil
}

// split cuts a pattern at every "/". An escaped "/" is a "/" too: no name in
// a path can hold one.
func split(s string) ([]string, error) {
	var parts []string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '/':
			parts = append(parts, b.String())
			b.Reset()
		case s[i] == '\\' && i+1 == len(s):
			return nil, ErrBackslash
		case s[i] == '\\' && s[i+1] != '/':
			b.WriteString(s[i : i+2])
			i++
		case s[i] == '\\':
			// The "/" that follows is read next.
		default:
			b.WriteByte(s[i])
		}
	}
	return append(parts, b.String()), nil
}

// compileGlob reads one segment. Every backslash in it is followed by a
// character: split has seen to that.
func compileGlob(s string) ([]token, error) {
	var out []token
	for s != "" {
		r, n := next(s)
		s = s[n:]
		switch r {
		case '*':
			if len(out) == 0 || out[len(out)-1].kind != star {
				out = append(out, token{kind: star})
			}
		case '?':
			out = append(out, token{kind: one})
		case '[':
			t, rest, err := compileSet(s)
			if err != nil {
				return nil, err
			}
			out, s = append(out, t), rest
		case '\\':
			r, n = next(s)
			s = s[n:]
			out = append(out, token{kind: char, char: r})
		default:
			out = append(out, token{kind: char, char: r})
		}
	}
	return out, nil
}

// compileSet reads a set, from after its "[", and returns what follows it. As
// in Git, a "]" in the first place and a "-" in the last are characters.
func compileSet(s string) (t token, rest string, err error) {
	t.kind = set
	if s != "" && (s[0] == '!' || s[0] == '^') {
		t.negate = true
		s = s[1:]
	}
	for first := true; ; first = false {
		if s == "" {
			return token{}, "", ErrUnclosedSet
		}
		if s[0] == ']' && !first {
			return t, s[1:], nil
		}
		var lo rune
		if lo, s = setChar(s); s == "" {
			return token{}, "", ErrUnclosedSet
		}
		hi := lo
		if len(s) > 1 && s[0] == '-' && s[1] != ']' {
			hi, s = setChar(s[1:])
		}
		t.ranges = append(t.ranges, runeRange{lo, hi})
	}
}

// setChar reads one character of a set, escaped or not.
func setChar(s string) (rune, string) {
	r, n := next(s)
	if r == '\\' && n < len(s) {
		s = s[n:]
		r, n = next(s)
	}
	return r, s[n:]
}

// next reads the first character of s, which is not empty. A byte that is not
// UTF-8 (Git allows any in a path) is a character of its own, unlike any other.
func next(s string) (rune, int) {
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && n == 1 {
		return utf8.MaxRune + 1 + rune(s[0]), 1
	}
	return r, n
}

// match tells whether the pattern matches the whole path. When a name does
// not match, only the last "**" takes one more name: an earlier one could not
// do better. So the time is at most the product of the two lengths.
func (p pattern) match(path string) bool {
	pi := 0
	rest, more := path, true // the names not matched yet
	backPi, backRest := -1, ""
	for more {
		name, after, ok := strings.Cut(rest, "/")
		switch {
		case pi < len(p) && p[pi].anyDepth:
			pi++
			if pi == len(p) {
				return true
			}
			backPi, backRest = pi, rest
			continue
		case pi < len(p) && matchName(p[pi].glob, name):
			pi++
			rest, more = after, ok
			continue
		case backPi < 0:
			return false
		}
		_, after, ok = strings.Cut(backRest, "/")
		if !ok {
			return false
		}
		pi, rest, backRest = backPi, after, after
	}
	for pi < len(p) && p[pi].anyDepth {
		pi++
	}
	return pi == len(p)
}

// matchName matches one name in the same way, with "*" for "**".
func matchName(g []token, name string) bool {
	gi, i := 0, 0
	backGi, backI := -1, 0
	for i < len(name) {
		if gi < len(g) && g[gi].kind == star {
			gi++
			backGi, backI = gi, i
			continue
		}
		r, n := next(name[i:])
		if gi < len(g) && g[gi].matches(r) {
			gi++
			i += n
			continue
		}
		if backGi < 0 {
			return false
		}
		_, n = next(name[backI:])
		backI += n
		gi, i = backGi, backI
	}
	for gi < len(g) && g[gi].kind == star {
		gi++
	}
	return gi == len(g)
}

// matches tells whether a token other than a star matches a character.
func (t token) matches(r rune) bool {
	switch t.kind {
	case char:
		return t.char == r
	case one:
		return true
	case set:
		for _, x := range t.ranges {
			if x.lo <= r && r <= x.hi {
				return !t.negate
			}
		}
		return t.negate
	}
	return false
}
