package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrNotPublic is returned when a repository cannot be cloned without a
// password, or does not exist.
var ErrNotPublic = errors.New("the repository was not found, or it is not public")

// Clone makes a bare clone of the public repository at url in dir, without
// file contents: commits and trees are all a replay needs. dir must not
// exist or must be empty.
//
// Only https is allowed, for the clone and for every redirect. No hook, no
// credential helper and no prompt is used, so a repository that asks for a
// password fails with ErrNotPublic.
func Clone(ctx context.Context, url, dir string) error {
	args := []string{
		"-c", "protocol.allow=never",
		"-c", "protocol.https.allow=always",
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "credential.helper=",
		"-c", "core.fsmonitor=false",
		"clone", "--bare", "--filter=blob:none", "--no-tags", "--single-branch", "--quiet",
		"--", url, dir,
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(gitEnv(), "GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_ALLOW_PROTOCOL=https")
	ownGroup(cmd)
	cmd.WaitDelay = 3 * time.Second
	stderr := &limitedBuffer{max: maxStderr}
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return ErrGitNotFound
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		msg := strings.TrimSpace(stderr.String())
		if notPublic(msg) {
			return ErrNotPublic
		}
		return &gitError{args: []string{"clone"}, err: err, stderr: lastLine(msg)}
	}
	return nil
}

// notPublic tells, from git's message, a repository that needs a login or is
// missing (git does not say which, on purpose, for a private repository).
func notPublic(msg string) bool {
	m := strings.ToLower(msg)
	for _, s := range []string{
		"authentication failed",
		"could not read username",
		"could not read password",
		"terminal prompts disabled",
		"repository not found",
		"not found",
		"returned error: 401",
		"returned error: 403",
		"returned error: 404",
	} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return s
}
