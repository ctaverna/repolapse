package browser

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ctaverna/repolapse/internal/testbrowser"
)

const testPage = "<!doctype html><html><body>stand-in page</body></html>"

// privateTemp makes the temporary folder of the test a new one, which must be empty again at the end.
func privateTemp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, dir)
	}
	t.Cleanup(func() {
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("left in the temporary folder: %v", entries)
		}
	})
	return dir
}

func start(t *testing.T, mode string, o Options) (*testbrowser.Fake, *Browser, error) {
	t.Helper()
	privateTemp(t)
	fake := testbrowser.Install(t, mode)
	o.Path = fake.Path
	if o.Timeout == 0 {
		o.Timeout = 3 * time.Second
	}
	if o.Grace == 0 {
		o.Grace = 300 * time.Millisecond
	}
	b, err := Start(context.Background(), o)
	if b != nil {
		t.Cleanup(func() { _ = b.Close() })
	}
	return fake, b, err
}

func TestStartOpenEvalClose(t *testing.T) {
	fake, b, err := start(t, testbrowser.OK, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Version() != "FakeChrome/1.0" {
		t.Errorf("version %q", b.Version())
	}
	ctx := context.Background()
	if err := b.Open(ctx, []byte(testPage)); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := b.EvalInto(ctx, "window.arcade && 1", &state); err != nil || state != "ready" {
		t.Fatalf("%q, %v", state, err)
	}
	var begun struct{ WebGL2 bool }
	if err := b.EvalInto(ctx, "window.arcade.capture.begin(640,360)", &begun); err != nil || !begun.WebGL2 {
		t.Fatalf("%+v, %v", begun, err)
	}
	dir := fake.Dir(t)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("no private folder: %v", err)
	}
	if runtimeHasUnixPermissions() {
		if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
			t.Errorf("the folder has the permissions %v", info.Mode().Perm())
		}
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
	checkGone(t, fake.PID(t))
	// Closing again does nothing.
	if err := b.Close(); err != nil {
		t.Error(err)
	}
}

func TestTheBrowserIsRunnedWithoutAWindowAndWithoutThePort(t *testing.T) {
	fake, b, err := start(t, testbrowser.OK, Options{})
	if err != nil {
		t.Fatal(err)
	}
	_ = b
	args := strings.Join(fake.Runs(t)[0], " ")
	for _, want := range []string{"--headless=new", "--remote-debugging-pipe", "--user-data-dir=", "--no-first-run", "--enable-unsafe-swiftshader"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %s in %s", want, args)
		}
	}
	for _, not := range []string{"--no-sandbox", "--remote-debugging-port", "--disable-web-security", "--allow-file-access"} {
		if strings.Contains(args, not) {
			t.Errorf("%s in %s", not, args)
		}
	}
	if !strings.HasSuffix(args, "about:blank") {
		t.Errorf("it opens something besides the page we make: %s", args)
	}
}

func TestADirectoryThatHasToBeRemovedAfterTheBrowserHasGone(t *testing.T) {
	_, b, err := start(t, testbrowser.OK, Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := b.dir
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%v", err)
	}
}

func TestNoStartSaysWhatTheBrowserSaid(t *testing.T) {
	fake, _, err := start(t, testbrowser.NoStart, Options{})
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("%v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "did not start") || !strings.Contains(msg, "exit status 1") {
		t.Errorf("%q", msg)
	}
	// The text is cleaned as that of ffmpeg is: no escape, no bell, no change of direction.
	if !strings.Contains(msg, "FATAL: no display found") || strings.ContainsAny(msg, "\x1b\x07\u202e") {
		t.Errorf("%q", msg)
	}
	checkGone(t, fake.PID(t))
}

func TestAnswersThatNeverComeAreGivenUpOn(t *testing.T) {
	for _, mode := range []string{testbrowser.Silent} {
		fake, _, err := start(t, mode, Options{Timeout: 300 * time.Millisecond})
		var e *Error
		if !errors.As(err, &e) || !strings.Contains(err.Error(), "did not answer for 300ms") {
			t.Errorf("%s: %v", mode, err)
		}
		checkGone(t, fake.PID(t))
	}
}

func TestWhatIsNotExpectedIsAnError(t *testing.T) {
	for _, mode := range []string{testbrowser.Garbage, testbrowser.Strange} {
		fake, _, err := start(t, mode, Options{})
		if err == nil || !strings.Contains(err.Error(), "said what was not expected") {
			t.Errorf("%s: %v", mode, err)
		}
		checkGone(t, fake.PID(t))
	}
}

func TestTheBrowserThatStopsHalfWay(t *testing.T) {
	fake, b, err := start(t, testbrowser.Dies, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := b.Open(ctx, []byte(testPage)); err != nil {
		t.Fatal(err)
	}
	_, err = b.Eval(ctx, "window.arcade.capture.frame(1,\"png\")")
	if err == nil || !strings.Contains(err.Error(), "stopped (exit status 1)") || !strings.Contains(err.Error(), "the GPU process crashed") {
		t.Errorf("%v", err)
	}
	dir := b.dir
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%v", err)
	}
	checkGone(t, fake.PID(t))
}

func TestAPageThatCrashes(t *testing.T) {
	_, b, err := start(t, testbrowser.Crashes, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := b.Open(ctx, []byte(testPage)); err != nil {
		t.Fatal(err)
	}
	var pe *PageError
	if _, err = b.Eval(ctx, "window.arcade.capture.frame(1,\"png\")"); !errors.As(err, &pe) || !strings.Contains(err.Error(), "crashed") {
		t.Errorf("%v", err)
	}
	// The next request does not wait for the timeout.
	t0 := time.Now()
	if _, err = b.Eval(ctx, "1"); !errors.As(err, &pe) || time.Since(t0) > time.Second {
		t.Errorf("%v after %v", err, time.Since(t0))
	}
}

func TestAnExceptionOfThePage(t *testing.T) {
	_, b, err := start(t, testbrowser.PageFails, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := b.Open(ctx, []byte(testPage)); err != nil {
		t.Fatal(err)
	}
	_, err = b.Eval(ctx, "window.arcade.capture.frame(1,\"png\")")
	var pe *PageError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "the picture could not be made") {
		t.Errorf("%v", err)
	}
}

func TestAnAnswerThatNeverComesToARequest(t *testing.T) {
	_, b, err := start(t, testbrowser.Hangs, Options{Timeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := b.Open(ctx, []byte(testPage)); err != nil {
		t.Fatal(err)
	}
	_, err = b.Eval(ctx, "window.arcade.capture.frame(1,\"png\")")
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("%v", err)
	}
}

func TestABrowserThatDoesNotEndWhenAskedIsKilled(t *testing.T) {
	fake, b, err := start(t, testbrowser.Stubborn, Options{Grace: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	dir := b.dir
	t0 := time.Now()
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if time.Since(t0) > 5*time.Second {
		t.Errorf("it took %v", time.Since(t0))
	}
	checkGone(t, fake.PID(t))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%v", err)
	}
}

func TestInterruptAtEachStage(t *testing.T) {
	// While it starts: the browser never answers.
	t.Run("start", func(t *testing.T) {
		privateTemp(t)
		fake := testbrowser.Install(t, testbrowser.Silent)
		ctx, cancel := context.WithCancel(context.Background())
		waited := make(chan struct{})
		go func() { fake.Started(t); cancel(); close(waited) }() // once it runs, not after a fixed time
		_, err := Start(ctx, Options{Path: fake.Path, Timeout: 30 * time.Second})
		<-waited
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
		checkGone(t, fake.PID(t))
	})
	// Before it starts.
	t.Run("before", func(t *testing.T) {
		privateTemp(t)
		fake := testbrowser.Install(t, testbrowser.OK)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := Start(ctx, Options{Path: fake.Path}); !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
	})
	// While it works: an evaluation that is never answered.
	t.Run("eval", func(t *testing.T) {
		privateTemp(t)
		fake := testbrowser.Install(t, testbrowser.Hangs)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		b, err := Start(ctx, Options{Path: fake.Path, Timeout: 30 * time.Second, Grace: 300 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Open(ctx, []byte(testPage)); err != nil {
			t.Fatal(err)
		}
		waited := make(chan struct{})
		go func() { fake.Asked(t, "capture.frame("); cancel(); close(waited) }() // once it is asked
		if _, err := b.Eval(ctx, "window.arcade.capture.frame(1,\"png\")"); !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
		<-waited
		dir := b.dir
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("%v", err)
		}
		checkGone(t, fake.PID(t))
	})
}

func TestAMessageOfMoreThanTheLimitIsRefused(t *testing.T) {
	// The reader stops at a message that is too large, as the answer to anything.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	b := &Browser{pipes: &pipes{fromBrowser: r}, msgs: make(chan message, 1), exited: make(chan struct{}), crashed: make(chan struct{})}
	go func() {
		chunk := make([]byte, 1<<20)
		for i := range chunk {
			chunk[i] = 'x'
		}
		for i := 0; i < maxMessage>>20+2; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}()
	go b.read()
	m, ok := <-b.msgs
	if !ok || m.bad == nil || !strings.Contains(m.bad.Error(), "64 MB") {
		t.Errorf("%+v %v", m, ok)
	}
	_ = r.Close()
	_ = w.Close()
}
