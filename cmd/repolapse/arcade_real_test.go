package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/browser"
	"github.com/ctaverna/repolapse/internal/out/mp4"
	"github.com/ctaverna/repolapse/internal/testffmpeg"
)

// realBrowserRequired is the variable that makes the test with a real browser fail, not skip, when there is none: the
// CI sets it on Linux, where the runner has Chrome.
const realBrowserRequired = "REPOLAPSE_REAL_BROWSER"

// TestRealBrowserWritesTheThreeFormats writes a picture, a GIF and a video of both views of a small history with a
// browser of the machine (R8.6). It checks their size and frames, that a frame is not of one colour, that two GIFs are
// the same, and that no browser and no temporary file is left. Without a browser it is skipped, unless
// REPOLAPSE_REAL_BROWSER is "required"; REPOLAPSE_BROWSER names the browser. The video is made by ffmpeg when there is
// one, and otherwise by the stand-in, which counts the frames that the browser gave; when required, ffmpeg must be
// there too, as in the CI on Linux.
func TestRealBrowserWritesTheThreeFormats(t *testing.T) {
	if testing.Short() {
		t.Skip("a real browser takes minutes")
	}
	path, err := browser.Find(os.Getenv("REPOLAPSE_BROWSER"))
	if err != nil {
		if os.Getenv(realBrowserRequired) == "required" {
			t.Fatalf("no browser, and %s=required: %v", realBrowserRequired, err)
		}
		t.Skipf("no browser to write the files with (%v): name one with REPOLAPSE_BROWSER", err)
	}
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	ffmpeg, err := mp4.Find(context.Background())
	if err != nil {
		if os.Getenv(realBrowserRequired) == "required" {
			t.Fatalf("no ffmpeg, and %s=required: %v", realBrowserRequired, err)
		}
		t.Logf("no ffmpeg (%v): the video goes to the stand-in, which counts its frames", err)
		testffmpeg.Install(t, testffmpeg.OK)
	}
	src := pageHistory(t)
	dir := t.TempDir()
	run := func(t *testing.T, out string, args ...string) string {
		t.Helper()
		_, stderr, code := arcadeRun(append(append([]string{"-o", out, "--browser", path}, args...), src)...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		nothingLeft(t, tmp)
		return stderr
	}
	for _, view := range []string{"authors", "sediments"} {
		t.Run(view, func(t *testing.T) {
			// The picture.
			out := filepath.Join(dir, view+".png")
			run(t, out, "--style", view)
			img := decodeWith(t, out, png.Decode)
			checkPicture(t, "the picture", img, 1920, 1080)

			// The GIF, twice: the same bytes.
			a, b := filepath.Join(dir, view+"-1.gif"), filepath.Join(dir, view+"-2.gif")
			frames := framesOf(t, run(t, a, "--style", view, "--duration", "10"))
			run(t, b, "--style", view, "--duration", "10")
			first, _ := os.ReadFile(a)
			second, _ := os.ReadFile(b)
			if !bytes.Equal(first, second) {
				t.Errorf("two runs gave two GIFs (%d and %d bytes)", len(first), len(second))
			}
			g, err := gif.DecodeAll(bytes.NewReader(first))
			if err != nil {
				t.Fatal(err)
			}
			if g.Config.Width != 576 || g.Config.Height != 324 {
				t.Errorf("the GIF is %dx%d", g.Config.Width, g.Config.Height)
			}
			// Frames that are the same as the one before may be one longer frame: the delays add up to the frames.
			delay := 0
			for _, d := range g.Delay {
				delay += d
			}
			if want := frames * 100 / 8; delay < want-len(g.Delay) || delay > want+len(g.Delay) {
				t.Errorf("the GIF lasts %d hundredths, want %d (%d frames at 8 a second)", delay, want, frames)
			}
			if frames < 8*12 {
				t.Errorf("%d frames: less than the 10 s of the show", frames)
			}
			// A frame holds only the part that changed: the last picture is all of them, one over the other.
			screen := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
			for _, f := range g.Image {
				draw.Draw(screen, f.Bounds(), f, f.Bounds().Min, draw.Over)
			}
			checkPicture(t, "the last picture of the GIF", screen, 576, 324)

			// The video.
			out = filepath.Join(dir, view+".mp4")
			frames = framesOf(t, run(t, out, "--style", view, "--duration", "10"))
			if ffmpeg == "" {
				data, _ := os.ReadFile(out)
				if want := fmt.Sprintf("frames=%d bytes=%d\n", frames, frames*1920*1080*4); string(data) != want {
					t.Errorf("the stand-in got %q, want %q", data, want)
				}
				return
			}
			checkVideo(t, ffmpeg, out, frames)
		})
	}
}

var framesLine = regexp.MustCompile(`\((\d+) frames\)`)

func framesOf(t *testing.T, stderr string) int {
	t.Helper()
	m := framesLine.FindStringSubmatch(stderr)
	if m == nil {
		t.Fatalf("no number of frames in %q", stderr)
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func decodeWith(t *testing.T, path string, decode func(io.Reader) (image.Image, error)) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// checkPicture checks the size of a picture, and that it is not of one colour: something was drawn.
func checkPicture(t *testing.T, what string, img image.Image, width, height int) {
	t.Helper()
	b := img.Bounds()
	if b.Dx() != width || b.Dy() != height {
		t.Errorf("%s is %dx%d, want %dx%d", what, b.Dx(), b.Dy(), width, height)
		return
	}
	colours := map[[3]uint32]bool{}
	for y := b.Min.Y; y < b.Max.Y && len(colours) < 50; y += 7 {
		for x := b.Min.X; x < b.Max.X; x += 7 {
			r, g, bl, _ := img.At(x, y).RGBA()
			colours[[3]uint32{r >> 8, g >> 8, bl >> 8}] = true
		}
	}
	if len(colours) < 50 {
		t.Errorf("%s has %d colours: nothing was drawn", what, len(colours))
	}
}

// checkVideo counts the frames of a video with ffmpeg, and checks its last one.
func checkVideo(t *testing.T, ffmpeg, path string, frames int) {
	t.Helper()
	out, err := exec.Command(ffmpeg, "-hide_banner", "-nostats", "-i", path, "-map", "0:v:0", "-c", "copy", "-f", "null", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg cannot read the video: %v\n%s", err, out)
	}
	m := regexp.MustCompile(`frame=\s*(\d+)`).FindAllSubmatch(out, -1)
	if m == nil {
		t.Fatalf("ffmpeg did not count the frames:\n%s", out)
	}
	if got, _ := strconv.Atoi(string(m[len(m)-1][1])); got != frames {
		t.Errorf("the video has %d frames, the program said %d", got, frames)
	}
	last := filepath.Join(t.TempDir(), "last.png")
	if out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-sseof", "-0.5", "-i", path, "-update", "1", "-frames:v", "1", last).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg cannot take the last frame: %v\n%s", err, out)
	}
	checkPicture(t, "the last frame of the video", decodeWith(t, last, png.Decode), 1920, 1080)
}

// nothingLeft checks that the temporary folder is empty and, where ps can tell, that no process names it: the browser
// and its profile are gone.
func nothingLeft(t *testing.T, tmp string) {
	t.Helper()
	if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
		t.Errorf("left in the temporary folder: %v", entries)
	}
	if runtime.GOOS == "windows" {
		return
	}
	out, err := exec.Command("ps", "-Ao", "pid=,command=").Output()
	if err != nil {
		t.Logf("ps: %v", err)
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, tmp) && !strings.Contains(line, " ps ") {
			t.Errorf("a process is left: %s", strings.TrimSpace(line))
		}
	}
}
