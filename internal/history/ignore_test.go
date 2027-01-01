package history

import (
	"context"
	"testing"

	"github.com/ctaverna/repolapse/internal/testrepo"
)

func TestNotIgnored(t *testing.T) {
	r := testrepo.New(t)
	r.Write(".gitignore", "*.html\n")
	ctx := context.Background()
	if !NotIgnored(ctx, r.Dir, "page.txt") {
		t.Error("a file that Git would take is said to be ignored")
	}
	if NotIgnored(ctx, r.Dir, "page.html") {
		t.Error("an ignored file is said to be one that Git would take")
	}
	if NotIgnored(ctx, t.TempDir(), "page.txt") {
		t.Error("a folder in no repository is said to be in one")
	}
}
