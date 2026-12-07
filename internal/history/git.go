package history

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

var (
	// ErrGitNotFound is returned when the git executable cannot be found.
	ErrGitNotFound = errors.New("git was not found in PATH: repolapse needs git to read the history")
	// ErrNotRepo is returned when the path is not a Git repository.
	ErrNotRepo = errors.New("not a git repository")
	// ErrNoCommits is returned when there is nothing to replay: an empty
	// repository, or a --since/--until window with no commits.
	ErrNoCommits = errors.New("no commits to replay")
)

// maxStderr bounds how much of git's stderr is kept for error messages.
const maxStderr = 8 << 10

// gitEnv is the environment every git invocation runs in: no optional index
// locks, no pager, no prompts, and untranslated messages.
func gitEnv() []string {
	return append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	)
}

// gitProc is a running git process whose stdout is read by the caller.
type gitProc struct {
	cmd    *exec.Cmd
	out    io.ReadCloser
	stderr *limitedBuffer
	args   []string
	ctx    context.Context
}

// startGit starts `git -C repo -c core.quotepath=off args...`. The arguments
// are passed as an array, never through a shell. If stdin is not nil it is
// fed to git by os/exec in its own goroutine, so a caller that reads stdout
// while git reads stdin cannot deadlock.
func startGit(ctx context.Context, repo string, stdin io.Reader, args ...string) (*gitProc, error) {
	full := append([]string{"-C", repo, "-c", "core.quotepath=off"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Env = gitEnv()
	cmd.Stdin = stdin
	p := &gitProc{cmd: cmd, stderr: &limitedBuffer{max: maxStderr}, args: args, ctx: ctx}
	cmd.Stderr = p.stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p.out = out
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrGitNotFound
		}
		return nil, err
	}
	return p, nil
}

// wait waits for git to exit. A failure carries git's own message.
func (p *gitProc) wait() error {
	err := p.cmd.Wait()
	if err == nil {
		return nil
	}
	if cerr := p.ctx.Err(); cerr != nil {
		return cerr
	}
	return &gitError{args: p.args, err: err, stderr: strings.TrimSpace(p.stderr.String())}
}

// kill stops git early (used when the reader gives up before EOF).
func (p *gitProc) kill() {
	_ = p.out.Close()
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	_ = p.cmd.Wait()
}

// runGit runs git to completion and returns its stdout.
func runGit(ctx context.Context, repo string, args ...string) ([]byte, error) {
	p, err := startGit(ctx, repo, nil, args...)
	if err != nil {
		return nil, err
	}
	data, rerr := io.ReadAll(p.out)
	if werr := p.wait(); werr != nil {
		return nil, werr
	}
	if rerr != nil {
		return nil, rerr
	}
	return data, nil
}

type gitError struct {
	args   []string
	err    error
	stderr string
}

func (e *gitError) Error() string {
	name := "git"
	if len(e.args) > 0 {
		name = "git " + e.args[0]
	}
	if e.stderr != "" {
		return fmt.Sprintf("%s failed: %s", name, e.stderr)
	}
	return fmt.Sprintf("%s failed: %v", name, e.err)
}

func (e *gitError) Unwrap() error { return e.err }

// limitedBuffer keeps at most max bytes and silently drops the rest.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return b.buf.String() }
