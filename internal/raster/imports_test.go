package raster

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestTheWebBuildDoesNotImportTheFont checks the packages the web player is
// built from: neither this package, nor golang.org/x/image, nor the arcade (which holds
// a font and its scripts) may be among them, or the WebAssembly file would grow.
func TestTheWebBuildDoesNotImportTheFont(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not in the path")
	}
	cmd := exec.Command(goTool, "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/repolapse-web")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := strings.Fields(string(out))
	if len(deps) < 20 {
		t.Fatalf("only %d packages listed:\n%s", len(deps), out)
	}
	for _, d := range deps {
		if strings.HasSuffix(d, "/internal/raster") || strings.HasPrefix(d, "golang.org/x/image") || strings.HasSuffix(d, "/internal/out/gif") || strings.HasSuffix(d, "/internal/arcade") {
			t.Errorf("the web build imports %s", d)
		}
	}
}
