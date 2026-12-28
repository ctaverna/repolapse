package browser

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestRealBrowser starts a browser of the machine, opens a page, reads a value back and ends it. It is the
// check of the pipes on each system: the descriptors 3 and 4 where there are any, and the inherited handles
// with --remote-debugging-io-pipes on Windows. It is skipped, with a message, when there is no browser.
// REPOLAPSE_BROWSER names the one to use. With REPOLAPSE_REAL_BROWSER=required, as in the CI on Linux, it fails
// instead of being skipped.
func TestRealBrowser(t *testing.T) {
	required := os.Getenv("REPOLAPSE_REAL_BROWSER") == "required"
	path, err := Find(os.Getenv("REPOLAPSE_BROWSER"))
	if err != nil {
		if required {
			t.Fatalf("no browser, and REPOLAPSE_REAL_BROWSER=required: %v", err)
		}
		t.Skipf("no browser to try the pipes with (%v): name one with REPOLAPSE_BROWSER", err)
	}
	privateTemp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	b, err := Start(ctx, Options{Path: path})
	if err != nil {
		if runtime.GOOS == "linux" && strings.Contains(err.Error(), "sandbox") && !required {
			t.Skipf("this system does not let the browser use its sandbox, which is never turned off: %v", err)
		}
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	t.Logf("browser: %s", b.Version())
	dir := b.dir

	page := `<!doctype html><html><head><meta charset="utf-8"><title>pipes</title></head><body>` +
		`<script>window.answer = 6 * 7; window.text = "caf\u00e9 \u2192 " + navigator.userAgent.length;</script></body></html>`
	if err := b.Open(ctx, []byte(page)); err != nil {
		t.Fatal(err)
	}
	var answer float64
	for {
		if err := b.EvalInto(ctx, "window.answer || 0", &answer); err != nil {
			t.Fatal(err)
		}
		if answer != 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("the page did not run its script")
		case <-time.After(50 * time.Millisecond):
		}
	}
	if answer != 42 {
		t.Errorf("the value read back is %v, want 42", answer)
	}
	// A value that is a promise is awaited, and what is not ASCII goes through as it is.
	var text string
	if err := b.EvalInto(ctx, `(async () => { await new Promise((r) => setTimeout(r, 10)); return window.text.slice(0, 6); })()`, &text); err != nil || text != "café →" {
		t.Errorf("%q, %v", text, err)
	}
	if _, err := b.Eval(ctx, "throw new Error('on purpose')"); err == nil || !strings.Contains(err.Error(), "on purpose") {
		t.Errorf("an exception of the page: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the private folder is still there: %v", err)
	}
	select {
	case <-b.exited:
	default:
		t.Error("the browser is still running")
	}
}
