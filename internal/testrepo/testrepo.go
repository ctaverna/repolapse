// Package testrepo builds small, deterministic Git repositories for tests.
//
// Every commit gets a fixed author and a date that advances six hours at a
// time from 2001-01-01 10:00 UTC, whatever the machine's own git
// configuration says.
package testrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Repo is a repository in a temporary directory.
type Repo struct {
	t      testing.TB
	Dir    string
	clock  time.Time
	author string
}

// New creates an empty repository, or skips the test if git is missing.
func New(t testing.TB) *Repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r := &Repo{
		t:      t,
		Dir:    t.TempDir(),
		clock:  time.Date(2001, 1, 1, 10, 0, 0, 0, time.UTC),
		author: "Ada Lovelace",
	}
	r.Git("init", "-q", "-b", "main")
	r.Git("config", "commit.gpgsign", "false")
	r.Git("config", "core.autocrlf", "false")
	return r
}

// Author sets the author of the following commits.
func (r *Repo) Author(name string) { r.author = name }

// Tick advances the clock by six hours. Commit does it by itself; call Tick
// before a merge or another command that creates a commit through Git.
func (r *Repo) Tick() { r.clock = r.clock.Add(6 * time.Hour) }

// Skip advances the clock by d without committing.
func (r *Repo) Skip(d time.Duration) { r.clock = r.clock.Add(d) }

// Write creates or replaces a file, and its directories.
func (r *Repo) Write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.Dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// Remove deletes a file.
func (r *Repo) Remove(path string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.Dir, filepath.FromSlash(path))); err != nil {
		r.t.Fatal(err)
	}
}

// Commit stages everything and commits it, even if nothing changed. It
// returns the commit's hash.
func (r *Repo) Commit(msg string) string {
	r.t.Helper()
	r.Tick()
	r.Git("add", "-A")
	r.Git("commit", "-q", "--allow-empty", "-m", msg)
	return r.Git("rev-parse", "HEAD")
}

// Git runs git in the repository and returns its trimmed output.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Dir
	date := r.clock.Format("2006-01-02T15:04:05") + " +0000"
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME="+r.author,
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_COMMITTER_NAME="+r.author,
		"GIT_COMMITTER_EMAIL=author@example.com",
		"GIT_AUTHOR_DATE="+date,
		"GIT_COMMITTER_DATE="+date,
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
