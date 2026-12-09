// Package history reads the history of a Git repository: the commits in
// replay order, and for each one the files it adds, modifies and deletes.
//
// Every commit's changes are relative to the previously replayed commit, not
// to its parent. For linear history the two are the same; for merges and for
// the commits git lists in a different order than they were made, this is
// what keeps the replayed tree equal to the real tree of every commit.
package history

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Change is one file touched by a commit.
type Change struct {
	// Status is git's one-letter status: 'A' added, 'M' modified, 'D'
	// deleted, 'T' type changed.
	Status byte
	Path   string
}

// Commit is one commit in replay order.
type Commit struct {
	Hash    string
	Short   string
	Author  string  // as git shortlog -sn counts them (honours .mailmap)
	Date    string  // author date, YYYY-MM-DD, in the author's own time zone
	Hour    float64 // author's local time of day, 0 <= Hour < 24
	TZ      string  // UTC offset such as "-07:00", or "Z"
	CTime   int64   // committer time, Unix seconds
	Subject string
	// Changes are relative to the previously replayed commit (to the empty
	// tree for the first commit of a repository).
	Changes []Change

	parent string // first parent, for the first commit only
}

// History is a replayable history.
type History struct {
	Repo string
	// Initial holds the files present before the first commit of the
	// window: empty for a whole history, the parent's tree when --since cuts
	// into the middle of one.
	Initial []string
	Commits []Commit
}

// Options select the window of history to read.
type Options struct {
	// Since and Until are passed to git log as --since= and --until=.
	Since, Until string
}

const (
	fieldSep  = '\x1f'
	recordSep = '\x1e'
)

// logFormat: hash, short hash, author, author date, committer time, parents,
// subject.
const logFormat = "--format=%H%x1f%h%x1f%aN%x1f%aI%x1f%ct%x1f%P%x1f%s%x1e"

// Load reads the history of the repository at repo.
func Load(ctx context.Context, repo string, opts Options) (*History, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, ErrGitNotFound
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", repo, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s: not a directory", repo)
	}
	if _, err := runGit(ctx, abs, "rev-parse", "--git-dir"); err != nil {
		var ge *gitError
		if errors.As(err, &ge) {
			return nil, fmt.Errorf("%s: %w", repo, ErrNotRepo)
		}
		return nil, err
	}
	if _, err := runGit(ctx, abs, "rev-parse", "-q", "--verify", "HEAD^{commit}"); err != nil {
		var ge *gitError
		if errors.As(err, &ge) {
			return nil, fmt.Errorf("%s: %w (the repository is empty)", repo, ErrNoCommits)
		}
		return nil, err
	}

	h := &History{Repo: abs}
	if h.Commits, err = readLog(ctx, abs, opts); err != nil {
		return nil, err
	}
	if len(h.Commits) == 0 {
		return nil, fmt.Errorf("%s: %w in the selected window", repo, ErrNoCommits)
	}
	if parent := h.Commits[0].parent; parent != "" {
		out, err := runGit(ctx, abs, "ls-tree", "-r", "--name-only", "-z", parent)
		if err != nil {
			return nil, err
		}
		h.Initial = splitNul(out)
	}
	if err := readChanges(ctx, abs, h.Commits); err != nil {
		return nil, err
	}
	return h, nil
}

// Files returns the set of files present after the last commit.
func (h *History) Files() map[string]struct{} {
	files := make(map[string]struct{}, len(h.Initial))
	for _, p := range h.Initial {
		files[p] = struct{}{}
	}
	for i := range h.Commits {
		for _, c := range h.Commits[i].Changes {
			Apply(files, c)
		}
	}
	return files
}

// Apply applies one change to a set of files.
func Apply(files map[string]struct{}, c Change) {
	if c.Status == 'D' {
		delete(files, c.Path)
		return
	}
	files[c.Path] = struct{}{}
}

// Authors returns the number of commits per author.
func (h *History) Authors() map[string]int {
	n := make(map[string]int)
	for i := range h.Commits {
		n[h.Commits[i].Author]++
	}
	return n
}

func readLog(ctx context.Context, repo string, opts Options) ([]Commit, error) {
	args := []string{"log", "--no-show-signature", "--reverse"}
	if opts.Since != "" {
		args = append(args, "--since="+opts.Since)
	}
	if opts.Until != "" {
		args = append(args, "--until="+opts.Until)
	}
	args = append(args, logFormat, "HEAD")
	p, err := startGit(ctx, repo, nil, args...)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(p.out, 1<<20)
	var commits []Commit
	for {
		rec, err := br.ReadString(recordSep)
		if err != nil && !errors.Is(err, io.EOF) {
			p.kill()
			return nil, err
		}
		rec = strings.Trim(strings.TrimSuffix(rec, string(recordSep)), "\r\n")
		if rec != "" {
			c, perr := parseRecord(rec)
			if perr != nil {
				p.kill()
				return nil, perr
			}
			commits = append(commits, c)
		}
		if err != nil {
			break
		}
	}
	if err := p.wait(); err != nil {
		return nil, err
	}
	return commits, nil
}

func parseRecord(rec string) (Commit, error) {
	f := strings.SplitN(rec, string(fieldSep), 7)
	if len(f) != 7 {
		return Commit{}, fmt.Errorf("unexpected git log output: %q", truncate(rec, 80))
	}
	date, hour, tz := parseISO(f[3])
	ct, _ := strconv.ParseInt(strings.TrimSpace(f[4]), 10, 64)
	c := Commit{
		Hash: f[0], Short: f[1], Author: f[2],
		Date: date, Hour: hour, TZ: tz, CTime: ct, Subject: f[6],
	}
	if parents := strings.Fields(f[5]); len(parents) > 0 {
		c.parent = parents[0]
	}
	return c, nil
}

// parseISO takes git's strict ISO 8601 author date ("2012-03-28T14:03:11-07:00")
// and returns the date, the local time of day in hours and the offset. It is
// forgiving: a date it cannot read becomes noon.
func parseISO(iso string) (date string, hour float64, tz string) {
	date, hour, tz = iso, 12, "Z"
	if len(iso) >= 10 {
		date = iso[:10]
	}
	if len(iso) >= 16 {
		hh, err1 := strconv.Atoi(iso[11:13])
		mm, err2 := strconv.Atoi(iso[14:16])
		if err1 == nil && err2 == nil {
			hour = float64(hh) + float64(mm)/60
		}
	}
	if len(iso) > 19 {
		tz = iso[19:]
	}
	return date, hour, tz
}

// readChanges runs one `git diff-tree --stdin` for the whole history. Each
// commit is diffed against the previously replayed one.
func readChanges(ctx context.Context, repo string, commits []Commit) error {
	pr, pw := io.Pipe()
	go func() {
		// A bufio.Writer's errors are sticky: Flush reports the first one.
		w := bufio.NewWriterSize(pw, 1<<16)
		for i := range commits {
			_, _ = w.WriteString(commits[i].Hash)
			switch {
			case i > 0:
				_ = w.WriteByte(' ')
				_, _ = w.WriteString(commits[i-1].Hash)
			case commits[0].parent != "":
				_ = w.WriteByte(' ')
				_, _ = w.WriteString(commits[0].parent)
			}
			_ = w.WriteByte('\n')
		}
		_ = pw.CloseWithError(w.Flush())
	}()
	p, err := startGit(ctx, repo, pr,
		"diff-tree", "--stdin", "--root", "--always", "-r", "--no-renames", "--name-status", "-z")
	if err != nil {
		_ = pr.Close()
		return err
	}
	perr := parseDiffTree(p.out, commits)
	if perr != nil {
		p.kill()
		_ = pr.Close()
		return perr
	}
	return p.wait()
}

// parseDiffTree reads the NUL-separated output of diff-tree --stdin: a header
// token holding the commit hash, then (status, path) pairs.
func parseDiffTree(r io.Reader, commits []Commit) error {
	br := bufio.NewReaderSize(r, 1<<20)
	intern := make(map[string]string)
	idx := -1
	for {
		tok, err := br.ReadString(0)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		tok = strings.TrimPrefix(strings.TrimSuffix(tok, "\x00"), "\n")
		if tok == "" && err != nil {
			break
		}
		if isHash(tok) {
			idx++
			if idx >= len(commits) || commits[idx].Hash != tok {
				return fmt.Errorf("unexpected commit %s in git diff-tree output (expected commit %d of %d)", tok, idx+1, len(commits))
			}
		} else if idx < 0 || tok == "" {
			return fmt.Errorf("unexpected git diff-tree output: %q", truncate(tok, 80))
		} else {
			path, perr := br.ReadString(0)
			if perr != nil && (!errors.Is(perr, io.EOF) || path == "") {
				return fmt.Errorf("truncated git diff-tree output after status %q", tok)
			}
			path = strings.TrimSuffix(path, "\x00")
			p, ok := intern[path]
			if !ok {
				p = path
				intern[p] = p
			}
			commits[idx].Changes = append(commits[idx].Changes, Change{Status: tok[0], Path: p})
		}
		if err != nil {
			break
		}
	}
	if idx != len(commits)-1 {
		return fmt.Errorf("git diff-tree described %d of %d commits", idx+1, len(commits))
	}
	return nil
}

func isHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func splitNul(b []byte) []string {
	var out []string
	for _, s := range strings.Split(string(b), "\x00") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
