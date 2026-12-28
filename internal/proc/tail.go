package proc

import (
	"regexp"
	"strings"
	"sync"
	"unicode"
)

// Tail keeps the last bytes that were written to it, and says the last lines of them.
type Tail struct {
	mu        sync.Mutex
	buf       []byte
	max       int
	truncated bool
}

// NewTail makes a Tail that keeps at most max bytes.
func NewTail(max int) *Tail { return &Tail{max: max} }

// Write keeps p. It never fails.
func (t *Tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append(t.buf[:0], t.buf[len(t.buf)-t.max:]...)
		t.truncated = true
	}
	return len(p), nil
}

// Lines is the last n lines of what was written, cleaned for a terminal and indented, or "" when
// nothing was.
func (t *Tail) Lines(n int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return LastLines(t.buf, t.truncated, n)
}

// escapes matches the escape sequences of a terminal: colours and cursor
// moves (CSI), and titles and links (OSC).
var escapes = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)?`)

// LastLines turns what a program wrote into the last n lines of text that is safe
// to show: invalid UTF-8 and control characters, such as an escape sequence or
// a bell, and the characters that change the direction of the text, are taken
// out, and a carriage return ends a line. With cut, the first line may be only
// the end of a line, and is left out.
func LastLines(b []byte, cut bool, n int) string {
	s := strings.ToValidUTF8(string(b), "\ufffd")
	s = escapes.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r':
			return '\n'
		case r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	lines := strings.Split(s, "\n")
	if cut && len(lines) > 1 {
		lines = lines[1:]
	}
	var out []string
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, "  "+l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return strings.Join(out, "\n")
}
