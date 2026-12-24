package source

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/ctaverna/repolapse/internal/histfile"
	"github.com/ctaverna/repolapse/internal/history"
)

// DefaultCloneTimeout is how long a clone may take.
const DefaultCloneTimeout = 120 * time.Second

// ErrOnlyHTTPS is returned for a remote address that is not an https URL.
var ErrOnlyHTTPS = errors.New("only https:// URLs are accepted for a remote repository")

// ErrCredentials is returned for a URL that holds a user name or a password.
var ErrCredentials = errors.New("a URL with a user name or a password is not accepted: it would show in the list of processes; only public repositories can be read")

// ErrCloneTimeout is returned when a clone takes too long.
var ErrCloneTimeout = errors.New("the clone took too long (see --clone-timeout)")

// scpLike matches git's short form "user@host:path".
var scpLike = regexp.MustCompile(`^[^/\s]+@[^/\s]+:`)

// isURL tells whether arg is an https URL.
func isURL(arg string) bool {
	return len(arg) >= 8 && strings.EqualFold(arg[:8], "https://")
}

// looksRemote tells whether arg is another kind of remote address: a scheme
// such as ssh:// or file://, git's user@host:path, or a remote helper such as
// ext::. It is only asked for something that is not a path that exists.
func looksRemote(arg string) bool {
	return strings.Contains(arg, "://") || scpLike.MatchString(arg) || strings.Contains(arg, "::")
}

// ParseURL checks an https URL and returns it in the form given to git.
func ParseURL(arg string) (string, error) {
	if !isURL(arg) {
		return "", ErrOnlyHTTPS
	}
	for _, r := range arg {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", fmt.Errorf("%q: a URL cannot hold spaces or control characters", arg)
		}
	}
	u, err := url.Parse(arg)
	if err != nil {
		return "", fmt.Errorf("%q: not a valid URL", truncate(arg, 80))
	}
	if u.User != nil || strings.Contains(u.Host, "@") {
		return "", ErrCredentials
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("%q: the URL has no host", truncate(arg, 80))
	}
	if strings.Trim(u.Path, "/") == "" {
		return "", fmt.Errorf("%q: the URL has no repository path", truncate(arg, 80))
	}
	u.Scheme = "https"
	u.Fragment = ""
	return u.String(), nil
}

// URLName is the name of the repository an address names: the last part of
// the path, without .git.
func URLName(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return "repository"
	}
	name := strings.TrimSuffix(path.Base(strings.TrimRight(p.Path, "/")), ".git")
	if name == "" || name == "." || name == "/" {
		return p.Hostname()
	}
	return name
}

// openURL clones a public repository into a temporary directory and reads its
// history. The directory is removed when the Source is closed, and at once on
// failure or when the program is interrupted.
func openURL(ctx context.Context, arg string, o Options) (*Source, error) {
	u, err := ParseURL(arg)
	if err != nil {
		return nil, err
	}
	timeout := o.CloneTimeout
	if timeout <= 0 {
		timeout = DefaultCloneTimeout
	}

	// An interrupt must stop git and remove the directory, not end the
	// program with the directory in place.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	tmp, err := os.MkdirTemp("", "repolapse-")
	if err != nil {
		return nil, err
	}
	cleanup := func() error { return os.RemoveAll(tmp) }

	cctx, cancel := context.WithTimeout(ctx, timeout)
	err = history.Clone(cctx, u, filepath.Join(tmp, "repo.git"))
	timedOut := errors.Is(cctx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	cancel()
	if err == nil {
		var h *history.History
		if h, err = history.Load(ctx, filepath.Join(tmp, "repo.git"), o.Options); err == nil {
			h.Repo = strings.TrimSuffix(u, ".git")
			m := histfile.Meta{Name: URLName(u), URL: h.Repo}
			return &Source{History: h, Meta: m, cleanup: cleanup}, nil
		}
	}
	_ = cleanup()
	switch {
	case timedOut:
		return nil, ErrCloneTimeout
	case ctx.Err() != nil:
		return nil, errors.New("interrupted")
	}
	return nil, err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
