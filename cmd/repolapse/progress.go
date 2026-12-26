package main

import (
	"io"
	"strings"
)

// progress shows the share of the work done on one line, when on.
type progress struct {
	w    io.Writer
	on   bool
	last int
	used bool
}

// message shows a line that clear erases.
func (p *progress) message(s string) {
	if p.on {
		printf(p.w, "\r%s", s)
		p.used = true
	}
}

// update shows done of total as a percentage, when the number changed.
func (p *progress) update(done, total int) {
	if !p.on || total < 1 {
		return
	}
	pct := done * 100 / total
	if pct == p.last && p.used {
		return
	}
	p.last = pct
	p.used = true
	printf(p.w, "\rrecording: %d%%", pct)
}

// clear erases the line.
func (p *progress) clear() {
	if p.on && p.used {
		printf(p.w, "\r%s\r", strings.Repeat(" ", 60))
	}
	p.used = false
	p.last = 0
}
