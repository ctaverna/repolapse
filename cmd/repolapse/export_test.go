package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/testrepo"
)

func exportRepo(t *testing.T) *testrepo.Repo {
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
	return r
}

func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = runWith(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

// A replay of an exported file is the replay of the repository.
func TestExportThenReplayGivesTheSamePlainOutput(t *testing.T) {
	r := exportRepo(t)
	want, _, code := runCLI(t, "--plain", "--duration", "5", r.Dir)
	if code != 0 {
		t.Fatalf("plain exit %d", code)
	}
	for _, name := range []string{"h.json", "h.json.gz"} {
		file := filepath.Join(t.TempDir(), name)
		_, errOut, code := runCLI(t, "export", "-o", file, r.Dir)
		if code != 0 {
			t.Fatalf("export %s: exit %d: %s", name, code, errOut)
		}
		if !strings.Contains(errOut, "exported 4 commits, 2 authors, 13 files") {
			t.Errorf("summary line: %q", errOut)
		}
		got, errOut, code := runCLI(t, "--plain", "--duration", "5", file)
		if code != 0 {
			t.Fatalf("replay %s: exit %d: %s", name, code, errOut)
		}
		if got != want {
			t.Errorf("%s: the replay of the file differs from the replay of the repository", name)
		}
		// The other commands accept it too.
		if _, errOut, code := runCLI(t, "stats", file); code != 0 {
			t.Errorf("stats %s: exit %d: %s", name, code, errOut)
		}
		if _, errOut, code := runCLI(t, "snapshot", "--frame", "30", "--size", "80x24", "--color", "none", file); code != 0 {
			t.Errorf("snapshot %s: exit %d: %s", name, code, errOut)
		}
	}
}

func TestExportToStandardOutput(t *testing.T) {
	r := exportRepo(t)
	out, _, code := runCLI(t, "export", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(out, `{"format":"repolapse-history"`) {
		t.Errorf("output starts with %.40q", out)
	}
	if strings.Contains(out, r.Dir) || strings.Contains(out, "@") {
		t.Errorf("the output holds the local path or an email address")
	}
}

func TestExportSameBytesTwice(t *testing.T) {
	r := exportRepo(t)
	a, _, _ := runCLI(t, "export", r.Dir)
	b, _, _ := runCLI(t, "export", r.Dir)
	if a != b {
		t.Errorf("two exports differ")
	}
}

func TestExportMaxCommits(t *testing.T) {
	r := exportRepo(t)
	file := filepath.Join(t.TempDir(), "h.json")
	_, errOut, code := runCLI(t, "export", "--max-commits", "3", "-o", file, r.Dir)
	if code != 1 || !strings.Contains(errOut, "4 commits") || !strings.Contains(errOut, "--max-commits 3") {
		t.Errorf("exit %d, message %q", code, errOut)
	}
	if _, err := os.Stat(file); err == nil {
		t.Errorf("a file was written")
	}
	if _, _, code := runCLI(t, "export", "--max-commits", "4", "-o", file, r.Dir); code != 0 {
		t.Errorf("exactly the limit: exit %d", code)
	}
}

func TestFileInputErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"format":"nope"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := runCLI(t, "--plain", bad); code != 1 || !strings.Contains(errOut, "not a repolapse history file") {
		t.Errorf("bad file: exit %d, %q", code, errOut)
	}
	r := exportRepo(t)
	good := filepath.Join(dir, "good.json")
	if _, _, code := runCLI(t, "export", "-o", good, r.Dir); code != 0 {
		t.Fatal("export failed")
	}
	if _, errOut, code := runCLI(t, "--plain", "--since", "2000-01-01", good); code != 1 || !strings.Contains(errOut, "do not apply to a history file") {
		t.Errorf("--since on a file: exit %d, %q", code, errOut)
	}
	// A plain text file is still "not a directory", as before.
	txt := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(txt, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := runCLI(t, "--plain", txt); code != 1 || !strings.Contains(errOut, "not a directory") {
		t.Errorf("text file: exit %d, %q", code, errOut)
	}
}

func TestExportUsage(t *testing.T) {
	if _, _, code := runCLI(t, "export"); code != 2 {
		t.Errorf("no source: exit %d", code)
	}
	if _, _, code := runCLI(t, "export", "--max-commits", "-1", "x"); code != 2 {
		t.Errorf("negative limit: exit %d", code)
	}
}

func TestExportAnonymize(t *testing.T) {
	r := exportRepo(t)
	out, errOut, code := runCLI(t, "export", "--anonymize", r.Dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, word := range []string{"Grace", "Hopper", "src", "doc", "readme", "module", "docs"} {
		if strings.Contains(out, word) {
			t.Errorf("the output holds %q", word)
		}
	}
	if strings.Contains(errOut, "as they are") {
		t.Errorf("the warning about names is printed for an anonymized export")
	}
	_, errOut, _ = runCLI(t, "export", r.Dir)
	if !strings.Contains(errOut, "as they are") {
		t.Errorf("no warning when names are written: %q", errOut)
	}
	named, _, _ := runCLI(t, "export", "--anonymize", "--name", "demo", r.Dir)
	if !strings.Contains(named, `"source":{"name":"demo"}`) {
		t.Errorf("--name was ignored: %.120s", named)
	}
}

func TestURLsAreChecked(t *testing.T) {
	for url, want := range map[string]string{
		"https://user:pw@example.com/o/r": "user name or a password",
		"ssh://git@example.com/o/r":       "only https://",
		"git@example.com:o/r.git":         "only https://",
		"http://example.com/o/r":          "only https://",
	} {
		_, errOut, code := runCLI(t, "stats", url)
		if code != 1 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, %q", url, code, errOut)
		}
	}
}
