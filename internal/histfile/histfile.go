// Package histfile writes and reads a history as a JSON file.
//
// The file holds what the replay needs and nothing else: author names,
// paths, and for each commit its date, short hash, subject and changes. It
// never holds email addresses, full hashes or the local path of the
// repository. The format is described in docs/history-format.md.
package histfile

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
)

const (
	// Format is the value of the "format" field.
	Format = "repolapse-history"
	// Version is the version of the format this package writes and reads.
	Version = 1
	// DefaultMaxSize is the default limit on the size of a file after
	// decompression.
	DefaultMaxSize = 64 << 20
)

// Meta is what a file says about itself, besides the history.
type Meta struct {
	// Name is the name of the repository, shown where the local path was.
	Name string `json:"name"`
	// URL is the address of the public repository, when there is one.
	URL string `json:"url,omitempty"`
	// Anonymized tells that names, paths and subjects were replaced.
	Anonymized bool `json:"-"`
}

// ErrLimit is returned when a file is larger than the limit.
var ErrLimit = errors.New("history file is larger than the limit")

// Encode writes h as JSON. The same history and meta always give the same
// bytes. WHEN gz is true the output is gzip-compressed.
func Encode(w io.Writer, h *history.History, m Meta, gz bool) (err error) {
	var zw *gzip.Writer
	if gz {
		zw, _ = gzip.NewWriterLevel(w, gzip.BestCompression)
		w = zw
	}
	bw := bufio.NewWriterSize(w, 1<<16)
	e := &encoder{w: bw}
	e.header(m)
	authors, paths := tables(h)
	e.strings("authors", authors.list)
	e.strings("paths", paths.list)
	e.ints("initial", h.Initial, paths)
	e.raw(`"commits":[`)
	for i := range h.Commits {
		if i > 0 {
			e.raw(",\n")
		}
		e.commit(&h.Commits[i], authors, paths)
	}
	e.raw("\n]}\n")
	if e.err != nil {
		return e.err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if zw != nil {
		return zw.Close()
	}
	return nil
}

// table gives each distinct string an index, in order of first use.
type table struct {
	idx  map[string]int
	list []string
}

func (t *table) of(s string) int {
	if i, ok := t.idx[s]; ok {
		return i
	}
	t.idx[s] = len(t.list)
	t.list = append(t.list, s)
	return len(t.list) - 1
}

// tables builds the author and path tables.
func tables(h *history.History) (authors, paths *table) {
	authors = &table{idx: map[string]int{}}
	paths = &table{idx: map[string]int{}}
	for _, p := range h.Initial {
		paths.of(p)
	}
	for i := range h.Commits {
		c := &h.Commits[i]
		authors.of(c.Author)
		for _, ch := range c.Changes {
			paths.of(ch.Path)
		}
	}
	return authors, paths
}

// encoder writes JSON pieces and remembers the first error.
type encoder struct {
	w   *bufio.Writer
	err error
}

func (e *encoder) raw(s string) {
	if e.err == nil {
		_, e.err = e.w.WriteString(s)
	}
}

func (e *encoder) str(s string) {
	if e.err != nil {
		return
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		e.err = err
		return
	}
	_, e.err = e.w.Write(bytes.TrimRight(b.Bytes(), "\n"))
}

func (e *encoder) header(m Meta) {
	e.raw(`{"format":`)
	e.str(Format)
	e.raw(`,"version":` + strconv.Itoa(Version))
	e.raw(`,"source":{"name":`)
	e.str(m.Name)
	if m.URL != "" {
		e.raw(`,"url":`)
		e.str(m.URL)
	}
	e.raw(`},"anonymized":` + strconv.FormatBool(m.Anonymized) + ",\n")
}

func (e *encoder) strings(key string, list []string) {
	e.raw(`"` + key + `":[`)
	for i, s := range list {
		if i > 0 {
			e.raw(",")
		}
		e.str(s)
	}
	e.raw("],\n")
}

func (e *encoder) ints(key string, list []string, paths *table) {
	e.raw(`"` + key + `":[`)
	for i, s := range list {
		if i > 0 {
			e.raw(",")
		}
		e.raw(strconv.Itoa(paths.of(s)))
	}
	e.raw("],\n")
}

func (e *encoder) commit(c *history.Commit, authors, paths *table) {
	e.raw(`{"a":` + strconv.Itoa(authors.of(c.Author)))
	e.raw(`,"d":`)
	e.str(c.Date)
	e.raw(`,"h":` + strconv.FormatFloat(c.Hour, 'g', -1, 64))
	e.raw(`,"z":`)
	e.str(c.TZ)
	e.raw(`,"t":` + strconv.FormatInt(c.CTime, 10))
	e.raw(`,"s":`)
	e.str(c.Short)
	e.raw(`,"m":`)
	e.str(c.Subject)
	e.raw(`,"c":`)
	var b strings.Builder
	for i, ch := range c.Changes {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte(ch.Status)
		b.WriteString(strconv.Itoa(paths.of(ch.Path)))
	}
	e.str(b.String())
	e.raw("}")
}

// Decode reads a history file, gzip-compressed or not. maxSize limits the
// number of bytes read after decompression; zero means DefaultMaxSize.
func Decode(r io.Reader, maxSize int64) (*history.History, Meta, error) {
	if maxSize <= 0 {
		maxSize = DefaultMaxSize
	}
	br := bufio.NewReaderSize(r, 1<<16)
	if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, Meta{}, fmt.Errorf("history file: %w", err)
		}
		defer func() { _ = zr.Close() }()
		r = zr
	} else {
		r = br
	}
	lr := &limitReader{r: r, left: maxSize}
	h, m, err := decode(json.NewDecoder(lr))
	if err != nil {
		if errors.Is(err, ErrLimit) || lr.hit {
			return nil, Meta{}, fmt.Errorf("history file: %w (%d bytes)", ErrLimit, maxSize)
		}
		return nil, Meta{}, fmt.Errorf("history file: %w", err)
	}
	return h, m, nil
}

// limitReader fails, instead of stopping quietly, once the limit is passed.
type limitReader struct {
	r    io.Reader
	left int64
	hit  bool
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.left <= 0 {
		l.hit = true
		return 0, ErrLimit
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}

// the commit as written in the file.
type rawCommit struct {
	A *int     `json:"a"`
	D *string  `json:"d"`
	H *float64 `json:"h"`
	Z *string  `json:"z"`
	T *int64   `json:"t"`
	S *string  `json:"s"`
	M *string  `json:"m"`
	C *string  `json:"c"`
}

type header struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	Source     Meta   `json:"source"`
	Anonymized bool   `json:"anonymized"`
}

func decode(dec *json.Decoder) (*history.History, Meta, error) {
	if err := expectDelim(dec, '{'); err != nil {
		return nil, Meta{}, err
	}
	var (
		hd         header
		seenHead   bool
		authors    []string
		paths      []string
		hasA, hasP bool
		h          = &history.History{}
	)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, Meta{}, err
		}
		key, _ := keyTok.(string)
		switch key {
		case "format":
			if err := dec.Decode(&hd.Format); err != nil {
				return nil, Meta{}, err
			}
		case "version":
			if err := dec.Decode(&hd.Version); err != nil {
				return nil, Meta{}, err
			}
		case "source":
			if err := dec.Decode(&hd.Source); err != nil {
				return nil, Meta{}, err
			}
		case "anonymized":
			if err := dec.Decode(&hd.Anonymized); err != nil {
				return nil, Meta{}, err
			}
		case "authors":
			if err := dec.Decode(&authors); err != nil {
				return nil, Meta{}, err
			}
			hasA = true
		case "paths":
			if err := dec.Decode(&paths); err != nil {
				return nil, Meta{}, err
			}
			hasP = true
		case "initial":
			var idx []int
			if err := dec.Decode(&idx); err != nil {
				return nil, Meta{}, err
			}
			if !hasP {
				return nil, Meta{}, errors.New(`"initial" comes before "paths"`)
			}
			for _, i := range idx {
				if i < 0 || i >= len(paths) {
					return nil, Meta{}, fmt.Errorf("initial: path index %d out of range (%d paths)", i, len(paths))
				}
				h.Initial = append(h.Initial, paths[i])
			}
		case "commits":
			if !seenHead {
				if err := checkHeader(hd); err != nil {
					return nil, Meta{}, err
				}
				seenHead = true
			}
			if !hasA || !hasP {
				return nil, Meta{}, errors.New(`"commits" comes before "authors" and "paths"`)
			}
			if err := decodeCommits(dec, h, authors, paths); err != nil {
				return nil, Meta{}, err
			}
		default:
			return nil, Meta{}, fmt.Errorf("unknown field %q", truncate(key, 40))
		}
	}
	if err := expectDelim(dec, '}'); err != nil {
		return nil, Meta{}, err
	}
	if !seenHead {
		if err := checkHeader(hd); err != nil {
			return nil, Meta{}, err
		}
	}
	if len(h.Commits) == 0 {
		return nil, Meta{}, fmt.Errorf("%w", history.ErrNoCommits)
	}
	m := hd.Source
	m.Anonymized = hd.Anonymized
	h.Repo = m.Name
	if h.Repo == "" {
		h.Repo = "history"
	}
	return h, m, nil
}

func checkHeader(hd header) error {
	if hd.Format != Format {
		return fmt.Errorf("not a repolapse history file (format %q)", truncate(hd.Format, 40))
	}
	if hd.Version != Version {
		return fmt.Errorf("version %d is not supported (this program reads version %d)", hd.Version, Version)
	}
	return nil
}

func decodeCommits(dec *json.Decoder, h *history.History, authors, paths []string) error {
	if err := expectDelim(dec, '['); err != nil {
		return err
	}
	for n := 1; dec.More(); n++ {
		var rc rawCommit
		if err := dec.Decode(&rc); err != nil {
			return fmt.Errorf("commit %d: %w", n, err)
		}
		c, err := toCommit(&rc, authors, paths)
		if err != nil {
			return fmt.Errorf("commit %d: %w", n, err)
		}
		h.Commits = append(h.Commits, c)
	}
	return expectDelim(dec, ']')
}

func toCommit(rc *rawCommit, authors, paths []string) (history.Commit, error) {
	if rc.A == nil || rc.D == nil || rc.H == nil || rc.Z == nil || rc.T == nil ||
		rc.S == nil || rc.M == nil || rc.C == nil {
		return history.Commit{}, errors.New("a field is missing")
	}
	if *rc.A < 0 || *rc.A >= len(authors) {
		return history.Commit{}, fmt.Errorf("author index %d out of range (%d authors)", *rc.A, len(authors))
	}
	if _, err := time.Parse("2006-01-02", *rc.D); err != nil {
		return history.Commit{}, fmt.Errorf("bad date %q", truncate(*rc.D, 20))
	}
	if !(*rc.H >= 0 && *rc.H < 24) {
		return history.Commit{}, fmt.Errorf("hour %v out of range", *rc.H)
	}
	if !validTZ(*rc.Z) {
		return history.Commit{}, fmt.Errorf("bad UTC offset %q", truncate(*rc.Z, 20))
	}
	if *rc.S == "" {
		return history.Commit{}, errors.New("empty short hash")
	}
	c := history.Commit{
		Hash: *rc.S, Short: *rc.S, Author: authors[*rc.A],
		Date: *rc.D, Hour: *rc.H, TZ: *rc.Z, CTime: *rc.T, Subject: *rc.M,
	}
	for _, item := range strings.Fields(*rc.C) {
		status := item[0]
		if status < 'A' || status > 'Z' {
			return history.Commit{}, fmt.Errorf("bad change %q", truncate(item, 20))
		}
		i, err := strconv.Atoi(item[1:])
		if err != nil || i < 0 || i >= len(paths) {
			return history.Commit{}, fmt.Errorf("bad path index in change %q (%d paths)", truncate(item, 20), len(paths))
		}
		c.Changes = append(c.Changes, history.Change{Status: status, Path: paths[i]})
	}
	return c, nil
}

// validTZ accepts "Z" and offsets such as "+01:00" or "-0700".
func validTZ(z string) bool {
	if z == "Z" {
		return true
	}
	if len(z) != 6 && len(z) != 5 {
		return false
	}
	if z[0] != '+' && z[0] != '-' {
		return false
	}
	digits := z[1:]
	if len(z) == 6 {
		if z[3] != ':' {
			return false
		}
		digits = z[1:3] + z[4:]
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := t.(json.Delim); !ok || d != want {
		return fmt.Errorf("expected %q", string(want))
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
