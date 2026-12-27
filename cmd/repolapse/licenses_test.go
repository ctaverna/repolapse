package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestThirdPartyLicensesAreUpToDate checks that THIRD-PARTY-LICENSES.txt lists
// every module linked into the binary, with its version, and holds the text of
// its licence as the module cache has it. It needs no network: the modules are
// in the cache, since the program is built from them. When it fails, run
// scripts/third-party-licenses.sh.
func TestThirdPartyLicensesAreUpToDate(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not in the path")
	}
	cmd := exec.Command(goTool, "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "THIRD-PARTY-LICENSES.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		path, rest, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		version, dir, _ := strings.Cut(rest, " ")
		if !strings.Contains(text, "\n"+path+" "+version+"\n") {
			t.Errorf("%s %s is linked in but is not in THIRD-PARTY-LICENSES.txt", path, version)
		}
		licence, err := os.ReadFile(filepath.Join(dir, "LICENSE"))
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if !strings.Contains(text, strings.TrimSpace(strings.ReplaceAll(string(licence), "\r\n", "\n"))) {
			t.Errorf("the licence of %s %s in THIRD-PARTY-LICENSES.txt is not the one of the module", path, version)
		}
	}
	if len(seen) < 6 || !seen["golang.org/x/image"] {
		t.Errorf("only %d modules found: %v", len(seen), seen)
	}
	if !strings.Contains(text, "Bigelow & Holmes") {
		t.Error("the licence of the Go fonts is missing")
	}
	ofl, err := os.ReadFile(filepath.Join("..", "..", "internal", "arcade", "page", "OFL.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, strings.TrimSpace(strings.ReplaceAll(string(ofl), "\r\n", "\n"))) {
		t.Error("the licence of the font of the arcade page is missing from THIRD-PARTY-LICENSES.txt: run scripts/third-party-licenses.sh")
	}
}
