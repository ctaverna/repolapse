// Package testbrowser is a stand-in for a browser, for tests. It needs no browser and works on every system: a
// test binary calls Main first thing in its TestMain, and Install gives the path of that binary as the
// browser. When it is run as the browser, the variable named EnvMode is set, so Main speaks the DevTools
// protocol of the pipes as a browser would, answers the expressions of the arcade page with made-up values,
// and exits.
package testbrowser

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The variables that tell the stand-in what to do.
const (
	// EnvMode chooses how the stand-in behaves; see the modes.
	EnvMode = "REPOLAPSE_FAKE_BROWSER"
	// EnvArgs is a file that gets the arguments of every run, one to a line, each run ended by a line with ---.
	EnvArgs = "REPOLAPSE_FAKE_BROWSER_ARGS"
	// EnvPID is a file that gets the process number of the run.
	EnvPID = "REPOLAPSE_FAKE_BROWSER_PID"
	// EnvLog is a file that gets the expressions the page is asked to evaluate, one to a line.
	EnvLog = "REPOLAPSE_FAKE_BROWSER_LOG"
	// EnvAfter is the number of frames that the modes Dies and Crashes let through.
	EnvAfter = "REPOLAPSE_FAKE_BROWSER_AFTER"
	// EnvShow is the number of frames of the show: the frame of that number says the show has ended. One when
	// it is not set.
	EnvShow = "REPOLAPSE_FAKE_BROWSER_SHOW"
)

// The modes.
const (
	// OK answers everything, and makes a picture of the size it is asked for.
	OK = "ok"
	// NoStart writes a complaint with control characters and ends with status 1, before it answers.
	NoStart = "no-start"
	// Silent reads and never answers.
	Silent = "silent"
	// Garbage answers with what is not JSON.
	Garbage = "garbage"
	// Strange answers the first request with JSON that is not a message of the protocol.
	Strange = "strange"
	// Dies ends with status 1 and a complaint in the middle of the frames: after EnvAfter of them.
	Dies = "dies"
	// Crashes tells that the page crashed, after EnvAfter frames, and then does not answer.
	Crashes = "crashes"
	// Hangs answers until the first frame, which it never answers.
	Hangs = "hangs"
	// Stubborn is OK, but does not end when asked: it has to be killed.
	Stubborn = "stubborn"
	// Busy never answers a frame and, as a browser whose page is at work, does not end when asked: it has to be killed.
	Busy = "busy"
	// PageFails is OK, but the page throws an exception when it is asked for a frame.
	PageFails = "page-fails"
	// NoWebGL is OK, with a page that has no WebGL 2.
	NoWebGL = "no-webgl"
	// Software is OK, with a page whose lights are drawn by the processor.
	Software = "software"
	// BadFrame is OK, but gives a frame that is not a picture.
	BadFrame = "bad-frame"
	// NeverReady is OK, but the page never starts.
	NeverReady = "never-ready"
	// FailedPage is OK, but the page says it could not read its data.
	FailedPage = "failed-page"
)

// Main plays the part of the browser when the variable of the mode is set and the arguments are those of a browser
// that is driven through pipes, and then does not return. Otherwise it does nothing: the same binary may be the
// stand-in of ffmpeg, which has its own variable.
func Main() {
	if mode := os.Getenv(EnvMode); mode != "" && slices.Contains(os.Args[1:], "--remote-debugging-pipe") {
		os.Exit(run(mode, os.Args[1:]))
	}
}

// Fake is an installed stand-in.
type Fake struct {
	// Path is the program to give as the browser.
	Path string
	// ArgsFile holds the arguments of the runs, PIDFile the process number of the last, LogFile the expressions.
	ArgsFile, PIDFile, LogFile string
}

// Install sets what the stand-in needs for the test, and gives its path. The mode is that of the next runs.
func Install(t testing.TB, mode string) *Fake {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f := &Fake{Path: self, ArgsFile: dir + string(os.PathSeparator) + "args.txt", PIDFile: dir + string(os.PathSeparator) + "pid.txt", LogFile: dir + string(os.PathSeparator) + "log.txt"}
	t.Setenv(EnvMode, mode)
	t.Setenv(EnvArgs, f.ArgsFile)
	t.Setenv(EnvPID, f.PIDFile)
	t.Setenv(EnvLog, f.LogFile)
	return f
}

// Mode changes the mode of the next runs.
func (f *Fake) Mode(t testing.TB, mode string) {
	t.Helper()
	t.Setenv(EnvMode, mode)
}

// After sets how many frames the modes Dies and Crashes let through.
func (f *Fake) After(t testing.TB, n int) {
	t.Helper()
	t.Setenv(EnvAfter, strconv.Itoa(n))
}

// Show sets how many frames the show has.
func (f *Fake) Show(t testing.TB, n int) {
	t.Helper()
	t.Setenv(EnvShow, strconv.Itoa(n))
}

// Runs gives the arguments of every run of the stand-in, in order.
func (f *Fake) Runs(t testing.TB) [][]string {
	t.Helper()
	data, err := os.ReadFile(f.ArgsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var runs [][]string
	var cur []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		switch line {
		case "":
		case "---":
			runs = append(runs, cur)
			cur = nil
		default:
			cur = append(cur, line)
		}
	}
	return runs
}

// Dir is the private folder of the last run: the folder of its profile.
func (f *Fake) Dir(t testing.TB) string {
	t.Helper()
	runs := f.Runs(t)
	if len(runs) == 0 {
		t.Fatal("the stand-in was not run")
	}
	for _, a := range runs[len(runs)-1] {
		if p, ok := strings.CutPrefix(a, "--user-data-dir="); ok {
			return parentOf(p)
		}
	}
	t.Fatal("the stand-in was run with no profile")
	return ""
}

func parentOf(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[:i]
	}
	return p
}

// PID is the process number of the last run, or 0 if there was none.
func (f *Fake) PID(t testing.TB) int {
	t.Helper()
	data, err := os.ReadFile(f.PIDFile)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}

// Started waits until a run has said its process number, and gives it. It fails the test after a minute.
func (f *Fake) Started(t testing.TB) int {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if n := f.PID(t); n > 0 {
			return n
		}
	}
	t.Error("timed out waiting for the browser to start")
	return 0
}

// Asked waits until the page has been asked to evaluate an expression that holds part. It fails the test after a
// minute.
func (f *Fake) Asked(t testing.TB, part string) {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		for _, e := range f.Expressions(t) {
			if strings.Contains(e, part) {
				return
			}
		}
	}
	t.Errorf("timed out waiting for the page to be asked %q", part)
}

// Expressions gives what the page was asked to evaluate, in order.
func (f *Fake) Expressions(t testing.TB) []string {
	t.Helper()
	data, err := os.ReadFile(f.LogFile)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

type request struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	SessionID string          `json:"sessionId"`
}

var (
	sizeOf  = regexp.MustCompile(`capture\.begin\((\d+),\s*(\d+)\)`)
	typeOf  = regexp.MustCompile(`capture\.frame\([^,]*,\s*"(\w+)"\)`)
	urlFile = regexp.MustCompile(`^file://(.*)$`)
)

func run(mode string, args []string) int {
	if path := os.Getenv(EnvArgs); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(args, "\n")+"\n---")
			_ = f.Close()
		}
	}
	if path := os.Getenv(EnvPID); path != "" {
		_ = os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644)
	}
	if mode == NoStart {
		fmt.Fprint(os.Stderr, "\x1b[31mFATAL\x1b[0m: no display \x07found\r\nsecond line \u202e here\n")
		return 1
	}
	in, out := os.NewFile(3, "in"), os.NewFile(4, "out")
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--remote-debugging-io-pipes="); ok {
			var r, w uintptr
			if _, err := fmt.Sscanf(v, "%d,%d", &r, &w); err == nil {
				in, out = os.NewFile(r, "in"), os.NewFile(w, "out")
			}
		}
	}
	send := func(v any) {
		b, _ := json.Marshal(v)
		_, _ = out.Write(append(b, 0))
	}
	reply := func(id int64, result any) { send(map[string]any{"id": id, "result": result}) }

	r := bufio.NewReaderSize(in, 1<<20)
	width, height, frames := 1920, 1080, 0
	after, _ := strconv.Atoi(os.Getenv(EnvAfter))
	show, _ := strconv.Atoi(os.Getenv(EnvShow))
	show = max(show, 1)
	for {
		line, err := r.ReadBytes(0)
		if err != nil {
			return 0 // the program closed its end: a browser ends then
		}
		var q request
		if json.Unmarshal(bytes.TrimRight(line, "\x00"), &q) != nil {
			continue
		}
		switch mode {
		case Silent:
			continue
		case Garbage:
			_, _ = out.Write([]byte("this is not JSON\x00"))
			continue
		case Strange:
			_, _ = out.Write([]byte(`{"hello":"world"}` + "\x00"))
			continue
		}
		switch q.Method {
		case "Browser.getVersion":
			reply(q.ID, map[string]any{"product": "FakeChrome/1.0"})
		case "Browser.close":
			reply(q.ID, map[string]any{})
			if mode == Stubborn || mode == Busy {
				continue
			}
			return 0
		case "Target.createTarget":
			reply(q.ID, map[string]any{"targetId": "T1"})
		case "Target.attachToTarget":
			reply(q.ID, map[string]any{"sessionId": "S1"})
		case "Page.enable", "Runtime.enable":
			reply(q.ID, map[string]any{})
		case "Page.navigate":
			var p struct {
				URL string `json:"url"`
			}
			_ = json.Unmarshal(q.Params, &p)
			m := urlFile.FindStringSubmatch(p.URL)
			if m == nil {
				send(map[string]any{"id": q.ID, "error": map[string]any{"code": -32000, "message": "not a file: " + p.URL}})
				continue
			}
			path := m[1]
			if len(path) > 2 && path[0] == '/' && path[2] == ':' {
				path = path[1:] // /C:/dir/file on Windows
			}
			if data, err := os.ReadFile(path); err != nil || !bytes.Contains(data, []byte("<html")) {
				send(map[string]any{"id": q.ID, "error": map[string]any{"code": -32000, "message": "the page is not there"}})
				continue
			}
			reply(q.ID, map[string]any{"frameId": "F1"})
		case "Runtime.evaluate":
			var p struct {
				Expression string `json:"expression"`
			}
			_ = json.Unmarshal(q.Params, &p)
			if path := os.Getenv(EnvLog); path != "" {
				if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
					_, _ = fmt.Fprintln(f, p.Expression)
					_ = f.Close()
				}
			}
			value := func(v any) { reply(q.ID, map[string]any{"result": map[string]any{"type": "object", "value": v}}) }
			expr := p.Expression
			switch {
			case strings.Contains(expr, "capture.begin("):
				if m := sizeOf.FindStringSubmatch(expr); m != nil {
					width, _ = strconv.Atoi(m[1])
					height, _ = strconv.Atoi(m[2])
				}
				value(map[string]any{"webgl2": mode != NoWebGL, "software": mode == Software})
			case strings.Contains(expr, "capture.goTo("):
				value(map[string]any{"steps": 100, "reached": true})
			case strings.Contains(expr, "capture.frame("):
				if mode == Hangs || mode == Busy {
					continue
				}
				if frames >= after && (mode == Dies || mode == Crashes) {
					if mode == Dies {
						fmt.Fprint(os.Stderr, "\x1b[1mfatal\x1b[0m: the GPU process crashed\n")
						return 1
					}
					send(map[string]any{"method": "Inspector.targetCrashed", "params": map[string]any{}, "sessionId": q.SessionID})
					continue
				}
				if mode == PageFails {
					reply(q.ID, map[string]any{"result": map[string]any{"type": "object"}, "exceptionDetails": map[string]any{
						"text": "Uncaught", "exception": map[string]any{"description": "Error: the picture could not be made\n    at frame (index.html:1:1)"},
					}})
					continue
				}
				frames++
				typ := "png"
				if m := typeOf.FindStringSubmatch(expr); m != nil {
					typ = m[1]
				}
				data := picture(width, height, typ, frames)
				if mode == BadFrame {
					data = "this is not a picture"
				}
				value(map[string]any{"data": data, "finished": frames >= show})
			case strings.Contains(expr, "window.arcade"):
				switch mode {
				case NeverReady:
					value("wait")
				case FailedPage:
					value("failed")
				default:
					value("ready")
				}
			default:
				value(nil)
			}
		default:
			send(map[string]any{"id": q.ID, "error": map[string]any{"code": -32601, "message": q.Method + " is not known"}})
		}
	}
}

// picture is a picture of the size, as base64: it differs with the number of the frame, and has more than one
// colour.
func picture(w, h int, typ string, n int) string {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / max(1, w-1)), G: uint8(y * 255 / max(1, h-1)), B: uint8(n * 40), A: 255})
		}
	}
	var buf bytes.Buffer
	if typ == "jpeg" {
		_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	} else {
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		_ = enc.Encode(&buf, img)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
