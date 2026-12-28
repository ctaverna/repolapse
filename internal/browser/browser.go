package browser

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ctaverna/repolapse/internal/proc"
)

const (
	// DefaultTimeout is how long an answer of the browser is awaited.
	DefaultTimeout = 60 * time.Second
	// DefaultGrace is how long the browser has to end after it was asked to.
	DefaultGrace = 3 * time.Second
	// maxMessage is the largest message of the browser that is read.
	maxMessage = 64 << 20
	// tailSize and tailLines are how much of what the browser says is kept and shown.
	tailSize  = 8 << 10
	tailLines = 10
	// removeTries is how many times the folder is removed on a system where files stay in use.
	removeTries = 40
)

// Options say how the browser is run.
type Options struct {
	// Path is the program, as Find gives it.
	Path string
	// Timeout is how long an answer is awaited; DefaultTimeout when zero.
	Timeout time.Duration
	// Grace is how long the browser has to end when asked, before it is killed; DefaultGrace when zero.
	Grace time.Duration
}

// Error is a failure of the browser: it did not start, it stopped, it did not answer, or it said what
// was not expected. Output is the last lines it wrote on its standard error, with the control characters
// taken out.
type Error struct {
	What   string
	Output string
	cause  error
}

func (e *Error) Error() string {
	s := "the browser " + e.What
	if e.Output != "" {
		s += ":\n" + e.Output
	}
	return s
}

func (e *Error) Unwrap() error { return e.cause }

// PageError is an exception of the page, or an expression that it did not take.
type PageError struct{ Text string }

func (e *PageError) Error() string { return "the page failed: " + e.Text }

// Browser is a running browser with no window.
type Browser struct {
	cmd     *exec.Cmd
	pipes   *pipes
	dir     string
	timeout time.Duration
	grace   time.Duration
	errs    *proc.Tail

	msgs    chan message
	exited  chan struct{}
	waited  error
	version string

	mu        sync.Mutex // one request at a time
	id        int64
	session   string
	closeOnce sync.Once
	closeErr  error

	// what the events said about the page, which the reader notes while a request waits or not
	events   sync.Mutex
	crashed  chan struct{}
	problems []string
}

// message is a message of the browser: the answer to a request, or an event.
type message struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *remoteError    `json:"error"`
	SessionID string          `json:"sessionId"`

	// bad is why what arrived could not be read as a message.
	bad error
}

type remoteError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Start runs the browser, with a profile of its own in a new private folder, and checks that it answers.
// Cancelling ctx ends it. Close must be called, and removes the folder.
func Start(ctx context.Context, o Options) (_ *Browser, err error) {
	b := &Browser{timeout: o.Timeout, grace: o.Grace, errs: proc.NewTail(tailSize), exited: make(chan struct{}), msgs: make(chan message, 4), crashed: make(chan struct{})}
	if b.timeout <= 0 {
		b.timeout = DefaultTimeout
	}
	if b.grace <= 0 {
		b.grace = DefaultGrace
	}
	if b.dir, err = os.MkdirTemp("", "repolapse-browser-"); err != nil {
		return nil, err
	}
	// Only the user can read the folder: the page, and the profile, which the browser fills.
	if err := os.Chmod(b.dir, 0o700); err != nil && runtime.GOOS != "windows" {
		_ = os.RemoveAll(b.dir)
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = b.Kill() // a browser that failed to start, or was interrupted, is not asked
		}
	}()
	profile := filepath.Join(b.dir, "profile")
	if err := os.Mkdir(profile, 0o700); err != nil {
		return nil, err
	}

	b.cmd = exec.CommandContext(ctx, o.Path)
	proc.Prepare(b.cmd)
	b.cmd.WaitDelay = 2 * time.Second
	b.cmd.Stderr = b.errs
	if b.pipes, err = connect(b.cmd); err != nil {
		return nil, err
	}
	b.cmd.Args = append(b.cmd.Args, arguments(profile, b.pipes.pipeArgs())...)
	if err := b.cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{What: "could not be run: " + err.Error(), cause: err}
	}
	b.pipes.release()
	go func() {
		b.waited = b.cmd.Wait()
		close(b.exited)
	}()
	go b.read()

	res, err := b.call(ctx, "", "Browser.getVersion", nil)
	if err != nil {
		return nil, b.starting(err)
	}
	var v struct {
		Product string `json:"product"`
	}
	if json.Unmarshal(res, &v) != nil || v.Product == "" {
		return nil, b.starting(&Error{What: "did not say what it is"})
	}
	b.version = v.Product
	return b, nil
}

// starting says that an error happened before the browser answered: a browser that stops or does not
// answer is one that did not start.
func (b *Browser) starting(err error) error {
	var e *Error
	if errors.As(err, &e) && strings.HasPrefix(e.What, "stopped") {
		e.What = "did not start" + strings.TrimPrefix(e.What, "stopped")
	}
	return err
}

// arguments are the options of the browser: no window, a profile of its own, the pipes, and nothing that
// asks the network or the user. The sandbox of the browser stays on.
func arguments(profile string, pipeArgs []string) []string {
	args := []string{
		"--headless=new",
		"--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check",
		"--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions",
		"--disable-default-apps", "--disable-crash-reporter", "--disable-breakpad", "--no-pings",
		"--password-store=basic", "--use-mock-keychain",
		"--disable-renderer-backgrounding", "--disable-background-timer-throttling", "--disable-backgrounding-occluded-windows",
		"--disable-dev-shm-usage", "--hide-scrollbars", "--mute-audio",
		// The lights are drawn by the processor when there is no graphics card the browser can use.
		"--enable-unsafe-swiftshader",
		// The only page the browser opens is ours, and it makes no request: nothing is looked up.
		"--host-resolver-rules=MAP * ~NOTFOUND",
	}
	args = append(args, pipeArgs...)
	return append(args, "about:blank")
}

// Version is what the browser says it is, such as "Chrome/126.0.0.0".
func (b *Browser) Version() string { return b.version }

// read reads the messages of the browser and gives them to whoever waits for them, until the pipe ends.
func (b *Browser) read() {
	defer close(b.msgs)
	r := bufio.NewReaderSize(b.pipes.fromBrowser, 1<<20)
	var buf []byte
	for {
		chunk, err := r.ReadSlice(0)
		if len(buf)+len(chunk) > maxMessage {
			b.msgs <- message{bad: fmt.Errorf("a message of more than %d MB", maxMessage>>20)}
			return
		}
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			return
		}
		var m message
		if err := json.Unmarshal(bytes.TrimRight(buf, "\x00"), &m); err != nil {
			m = message{bad: errors.New("a message that is not JSON")}
		}
		buf = buf[:0]
		if m.bad == nil && m.ID == 0 && m.Method == "" {
			m.bad = errors.New("a message that is neither an answer nor an event")
		}
		if m.bad == nil && m.ID == 0 {
			b.note(m)
			continue
		}
		select {
		case b.msgs <- m:
		case <-b.exited:
			return
		}
	}
}

// call sends a request and waits for its answer, for at most the timeout. Messages that are not its answer are
// skipped: the events are noted when they say the page failed.
func (b *Browser) call(ctx context.Context, session, method string, params any) (json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-b.crashed:
		return nil, &PageError{Text: "the page crashed"}
	default:
	}
	b.id++
	id := b.id
	request := map[string]any{"id": id, "method": method}
	if params != nil {
		request["params"] = params
	}
	if session != "" {
		request["sessionId"] = session
	}
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if _, err := b.pipes.toBrowser.Write(append(data, 0)); err != nil {
		return nil, b.stopped()
	}
	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	for {
		select {
		case m, ok := <-b.msgs:
			if !ok {
				return nil, b.stopped()
			}
			if m.bad != nil {
				return nil, &Error{What: "said what was not expected: " + m.bad.Error(), Output: b.errs.Lines(tailLines), cause: m.bad}
			}
			if m.ID != id {
				continue
			}
			if m.Error != nil {
				if session != "" {
					return nil, &PageError{Text: m.Error.Message}
				}
				return nil, &Error{What: fmt.Sprintf("refused %s: %s", method, m.Error.Message), Output: b.errs.Lines(tailLines)}
			}
			return m.Result, nil
		case <-b.exited:
			return nil, b.stopped()
		case <-b.crashed:
			return nil, &PageError{Text: "the page crashed"}
		case <-timer.C:
			return nil, &Error{What: fmt.Sprintf("did not answer for %s", b.timeout.Round(time.Millisecond)), Output: b.errs.Lines(tailLines)}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// note keeps what an event says about the page: that it crashed, or threw an exception.
func (b *Browser) note(m message) {
	b.events.Lock()
	defer b.events.Unlock()
	switch m.Method {
	case "Inspector.targetCrashed", "Target.targetCrashed":
		select {
		case <-b.crashed:
		default:
			close(b.crashed)
		}
	case "Runtime.exceptionThrown":
		var p struct {
			ExceptionDetails struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(m.Params, &p) == nil {
			text := p.ExceptionDetails.Exception.Description
			if text == "" {
				text = p.ExceptionDetails.Text
			}
			b.problems = append(b.problems, text)
			if len(b.problems) > 5 {
				b.problems = b.problems[1:]
			}
		}
	}
}

// Problems are the last exceptions that the page threw, cleaned for a terminal.
func (b *Browser) Problems() string {
	b.events.Lock()
	defer b.events.Unlock()
	return proc.LastLines([]byte(strings.Join(b.problems, "\n")), false, tailLines)
}

// stopped says that the browser is gone, or going: after it is waited for, how it ended.
func (b *Browser) stopped() error {
	select {
	case <-b.exited:
	case <-time.After(b.grace):
		return &Error{What: "stopped answering", Output: b.errs.Lines(tailLines)}
	}
	status := "it ended"
	var ee *exec.ExitError
	switch {
	case errors.As(b.waited, &ee):
		status = ee.String()
	case b.waited != nil:
		status = b.waited.Error()
	}
	return &Error{What: "stopped (" + status + ")", Output: b.errs.Lines(tailLines), cause: b.waited}
}

// Open puts the page in the private folder and opens it in a new tab. The page is the one and only that the
// browser opens. It gives back when the navigation has begun: the page tells by itself when it is ready.
func (b *Browser) Open(ctx context.Context, page []byte) error {
	path := filepath.Join(b.dir, "index.html")
	if err := os.WriteFile(path, page, 0o600); err != nil {
		return err
	}
	res, err := b.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"})
	if err != nil {
		return err
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(res, &target); err != nil || target.TargetID == "" {
		return &Error{What: "said what was not expected: no tab was made", Output: b.errs.Lines(tailLines)}
	}
	if res, err = b.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}); err != nil {
		return err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(res, &attached); err != nil || attached.SessionID == "" {
		return &Error{What: "said what was not expected: no session was made", Output: b.errs.Lines(tailLines)}
	}
	b.session = attached.SessionID
	// A script that is added before Page.enable does nothing, so the order here is the one that works.
	for _, method := range []string{"Page.enable", "Runtime.enable"} {
		if _, err := b.call(ctx, b.session, method, nil); err != nil {
			return err
		}
	}
	_, err = b.call(ctx, b.session, "Page.navigate", map[string]any{"url": fileURL(path)})
	return err
}

// fileURL is the address of a file of this machine.
func fileURL(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/dir/file
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// Eval runs an expression in the page, waits for its promise when it gives one, and gives the value as JSON.
func (b *Browser) Eval(ctx context.Context, expression string) (json.RawMessage, error) {
	if b.session == "" {
		return nil, errors.New("no page is open")
	}
	res, err := b.call(ctx, b.session, "Runtime.evaluate", map[string]any{"expression": expression, "awaitPromise": true, "returnByValue": true})
	if err != nil {
		return nil, err
	}
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(res, &r); err != nil {
		return nil, &Error{What: "said what was not expected: an answer that is not one", Output: b.errs.Lines(tailLines), cause: err}
	}
	if d := r.ExceptionDetails; d != nil {
		text := d.Exception.Description
		if text == "" {
			text = d.Text
		}
		return nil, &PageError{Text: proc.LastLines([]byte(text), false, 3)}
	}
	return r.Result.Value, nil
}

// EvalInto is Eval, with the value read into v.
func (b *Browser) EvalInto(ctx context.Context, expression string, v any) error {
	raw, err := b.Eval(ctx, expression)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return &Error{What: "said what was not expected: a value of another kind", Output: b.errs.Lines(tailLines), cause: err}
	}
	return nil
}

// Close ends the browser and everything it started, waits for it, and removes the folder. It can be called
// more than once, and from a deferred call after an error or an interrupt.
func (b *Browser) Close() error {
	b.closeOnce.Do(func() { b.closeErr = b.end(true) })
	return b.closeErr
}

// Kill ends the browser and everything it started at once, without asking, waits for it, and removes the folder:
// after an error or an interrupt, when its page may be busy and would keep it for the whole grace. It can be
// called more than once, and after Close, when it does nothing.
func (b *Browser) Kill() error {
	b.closeOnce.Do(func() { b.closeErr = b.end(false) })
	return b.closeErr
}

func (b *Browser) end(polite bool) error {
	if b.cmd != nil && b.cmd.Process != nil {
		select {
		case <-b.exited:
		default:
			if polite {
				// Asked to end, it ends the processes it started, and the profile is closed cleanly.
				b.sendClose()
				select {
				case <-b.exited:
				case <-time.After(b.grace):
				}
			}
			_ = proc.Kill(b.cmd)
			<-b.exited
		}
		// What the browser started and left behind has no use. The group still exists while one of its
		// processes does, and its number is not given to another process before that.
		_ = proc.Kill(b.cmd)
	}
	if b.pipes != nil {
		b.pipes.close()
	}
	return removeAll(b.dir)
}

// sendClose asks the browser to end, without waiting for the answer.
func (b *Browser) sendClose() {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = b.pipes.toBrowser.Write([]byte(`{"id":1000000000,"method":"Browser.close"}` + "\x00"))
	}()
	select {
	case <-done:
	case <-time.After(b.grace):
	}
}

// removeAll removes a folder, trying again for a while: on Windows the files of a browser that has just
// ended may stay in use for a moment.
func removeAll(dir string) error {
	if dir == "" {
		return nil
	}
	var err error
	for i := 0; i < removeTries; i++ {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		if runtime.GOOS != "windows" && i >= 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}
