package source

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

func TestParseURL(t *testing.T) {
	good := map[string]string{
		"https://github.com/o/r":          "https://github.com/o/r",
		"https://github.com/o/r.git":      "https://github.com/o/r.git",
		"HTTPS://github.com/o/r":          "https://github.com/o/r",
		"https://gitlab.com/g/s/r":        "https://gitlab.com/g/s/r",
		"https://host.example:8443/a/b":   "https://host.example:8443/a/b",
		"https://github.com/o/r#fragment": "https://github.com/o/r",
		"https://127.0.0.1:9/p.git":       "https://127.0.0.1:9/p.git",
	}
	for in, want := range good {
		got, err := ParseURL(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	bad := map[string]error{
		"http://github.com/o/r":             ErrOnlyHTTPS,
		"ssh://git@github.com/o/r":          ErrOnlyHTTPS,
		"git://github.com/o/r":              ErrOnlyHTTPS,
		"file:///etc":                       ErrOnlyHTTPS,
		"ext::sh -c touch /tmp/x":           ErrOnlyHTTPS,
		"git@github.com:o/r.git":            ErrOnlyHTTPS,
		"https://user:pw@github.com/o/r":    ErrCredentials,
		"https://token@github.com/o/r":      ErrCredentials,
		"https://a%40b@github.com/o/r":      ErrCredentials,
		"https://":                          nil,
		"https:///o/r":                      nil,
		"https://github.com":                nil,
		"https://github.com/":               nil,
		"https://github.com/o/r with space": nil,
		"https://github.com/o/r\nx":         nil,
		"https://github.com/o/r\x1b[0m":     nil,
		"https://exa mple.com/o/r":          nil,
	}
	for in, want := range bad {
		got, err := ParseURL(in)
		if err == nil {
			t.Errorf("%q: accepted as %q", in, got)
			continue
		}
		if want != nil && !errors.Is(err, want) {
			t.Errorf("%q: error %v, want %v", in, err, want)
		}
	}
}

func TestURLName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/r":       "r",
		"https://github.com/o/r.git":   "r",
		"https://github.com/o/r/":      "r",
		"https://gitlab.com/g/sub/rep": "rep",
	} {
		if got := URLName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Another kind of remote address, or a path that does not exist, is not
// cloned and never reaches git as a path to read.
func TestOtherRemotesAreRefused(t *testing.T) {
	for _, in := range []string{"ssh://git@host/o/r", "git@host:o/r.git", "ext::sh -c id", "file:///tmp/x", "http://host/o/r"} {
		_, err := Open(context.Background(), in, Options{})
		if !errors.Is(err, ErrOnlyHTTPS) {
			t.Errorf("%q: %v", in, err)
		}
	}
	// A directory that exists keeps its meaning, whatever its name looks like.
	dir := filepath.Join(t.TempDir(), "git@host:odd")
	if err := os.Mkdir(dir, 0o755); err == nil {
		_, err := Open(context.Background(), dir, Options{})
		if errors.Is(err, ErrOnlyHTTPS) {
			t.Errorf("an existing directory was taken for a remote address")
		}
	}
}

func TestOpenFileRefusesAWindow(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.json")
	if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Open(context.Background(), f, Options{Options: history.Options{Since: "2020-01-01"}})
	if !errors.Is(err, ErrWindowOnFile) {
		t.Errorf("got %v", err)
	}
}

// --- clone, against a repository served over https on this machine ---

// serve publishes a bare copy of r over https, with git's own HTTP backend,
// and returns the URL of the repository. It skips the test when git cannot
// be used like that here.
func serve(t *testing.T, r *testrepo.Repo) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skip("no git")
	}
	backend := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		t.Skip("git-http-backend is not installed")
	}
	root := t.TempDir()
	if o, err := exec.Command("git", "clone", "--bare", "-q", r.Dir, filepath.Join(root, "proj.git")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, o)
	}
	srv := httptest.NewTLSServer(&cgi.Handler{
		Path: backend,
		Env: []string{
			"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1",
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=uploadpack.allowFilter", "GIT_CONFIG_VALUE_0=true",
		},
	})
	t.Cleanup(srv.Close)
	trust(t, srv)
	return srv.URL + "/proj.git"
}

// trust makes git accept the certificate of a test server.
func trust(t *testing.T, srv *httptest.Server) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Git for Windows uses the system certificate store, not GIT_SSL_CAINFO")
	}
	pemFile := filepath.Join(t.TempDir(), "ca.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(pemFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_SSL_CAINFO", pemFile)
}

// ownTempDir points the temporary directory at an empty one, to see what a
// test leaves in it.
func ownTempDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, d)
	}
	return d
}

func empty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%d entries left in the temporary directory, first %s", len(entries), entries[0].Name())
	}
}

func cityRepo(t *testing.T) *testrepo.Repo {
	r := testrepo.New(t)
	for i := 0; i < 3; i++ {
		for j := 0; j < 4; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Author("Grace Hopper")
	r.Write("doc/readme.md", "r")
	r.Commit("docs")
	r.Remove("src/m0/f0.go")
	r.Commit("remove")
	return r
}

func TestCloneGivesTheSameHistoryAsTheRepository(t *testing.T) {
	r := cityRepo(t)
	url := serve(t, r)
	tmp := ownTempDir(t)

	want, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	src, err := Open(context.Background(), url, Options{})
	if err != nil {
		t.Fatalf("%v (if the certificate is the problem, this git ignores GIT_SSL_CAINFO)", err)
	}
	got := src.History
	if len(got.Commits) != len(want.Commits) {
		t.Fatalf("%d commits, want %d", len(got.Commits), len(want.Commits))
	}
	for i := range want.Commits {
		a, b := want.Commits[i], got.Commits[i]
		if a.Hash != b.Hash || a.Author != b.Author || a.Date != b.Date || a.Subject != b.Subject || len(a.Changes) != len(b.Changes) {
			t.Fatalf("commit %d differs: %+v / %+v", i, a, b)
		}
		for k := range a.Changes {
			if a.Changes[k] != b.Changes[k] {
				t.Fatalf("commit %d change %d differs", i, k)
			}
		}
	}
	if src.Meta.Name != "proj" || !strings.HasSuffix(src.Meta.URL, "/proj") {
		t.Errorf("meta %+v", src.Meta)
	}
	if err := src.Close(); err != nil {
		t.Error(err)
	}
	if err := src.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	empty(t, tmp)
}

func TestCloneWindow(t *testing.T) {
	r := cityRepo(t)
	url := serve(t, r)
	ownTempDir(t)
	src, err := Open(context.Background(), url, Options{Options: history.Options{Since: "2999-01-01"}})
	if err == nil {
		_ = src.Close()
		t.Fatalf("a window with no commits was accepted")
	}
	if !errors.Is(err, history.ErrNoCommits) {
		t.Errorf("got %v", err)
	}
}

func TestCloneFailureLeavesNothing(t *testing.T) {
	r := cityRepo(t)
	url := serve(t, r)
	tmp := ownTempDir(t)
	_, err := Open(context.Background(), strings.Replace(url, "proj.git", "missing.git", 1), Options{})
	if !errors.Is(err, history.ErrNotPublic) {
		t.Errorf("got %v", err)
	}
	empty(t, tmp)
}

func TestCloneNeverFollowsARedirectToHTTP(t *testing.T) {
	r := cityRepo(t)
	// A plain http server with the repository, and an https server that
	// sends everyone to it.
	plainSrv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plainSrv.Close)
	httpsURL := serve(t, r)
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, plainSrv.URL+req.URL.Path, http.StatusFound)
	}))
	t.Cleanup(redirect.Close)
	_ = httpsURL
	trust(t, redirect)
	tmp := ownTempDir(t)
	if _, err := Open(context.Background(), redirect.URL+"/proj.git", Options{}); err == nil {
		t.Fatal("a redirect to http was followed")
	}
	empty(t, tmp)
}

func TestCloneTimeout(t *testing.T) {
	slow := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		select {
		case <-req.Context().Done():
		case <-time.After(20 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)
	trust(t, slow)
	tmp := ownTempDir(t)
	start := time.Now()
	_, err := Open(context.Background(), slow.URL+"/p.git", Options{CloneTimeout: 500 * time.Millisecond})
	if !errors.Is(err, ErrCloneTimeout) {
		t.Errorf("got %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	empty(t, tmp)
}

func TestCloneCancelled(t *testing.T) {
	slow := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		select {
		case <-req.Context().Done():
		case <-time.After(20 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)
	trust(t, slow)
	tmp := ownTempDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	if _, err := Open(ctx, slow.URL+"/p.git", Options{}); err == nil {
		t.Fatal("no error after cancel")
	}
	empty(t, tmp)
}
