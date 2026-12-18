package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/source"
)

const defaultSize = "120x40"

// runSnapshot prints one frame of the replay: the frame the player would show
// at that point, drawn once.
func runSnapshot(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("repolapse snapshot", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since := fs.String("since", "", "first commit date to replay (passed to git log)")
	until := fs.String("until", "", "last commit date to replay (passed to git log)")
	duration := fs.Float64("duration", defaultDuration, "length of the replay in `seconds`")
	fps := fs.Int("fps", defaultFPS, "frames per second")
	size := fs.String("size", defaultSize, "size of the picture, in columns and rows: `WxH`")
	color := fs.String("color", "auto", "colours: auto, truecolor, 256, 16 or none")
	sceneryFlag := fs.String("scenery", "all", "what to draw besides the towers: all, none, or a list of trees, weather, traffic")
	hudFlag := fs.String("hud", "board,calendar,details", "which panels to draw: all, none, or a list of board, calendar, details, summary")
	frame := fs.Int("frame", 0, "the frame to show, from 1")
	at := fs.String("at", "", "show the first frame at or after this `date` (YYYY-MM-DD)")
	cloneTimeout := fs.Duration("clone-timeout", source.DefaultCloneTimeout, "longest time to clone a repository given as a URL")
	summary := fs.Bool("summary", false, "show the picture that stays at the end, with the summary")
	fs.Usage = func() {
		printf(stderr, "usage: repolapse snapshot [options] (--frame N | --at DATE) REPO\n")
		fs.PrintDefaults()
	}
	rest, err := parseInterspersed(fs, args)
	if err != nil {
		return 2
	}
	if len(rest) != 1 || ((*frame == 0) == (*at == "") && !*summary) {
		fs.Usage()
		return 2
	}
	if *fps < 1 || !(*duration > 0) {
		printf(stderr, "repolapse: --fps must be at least 1 and --duration positive\n")
		return 2
	}
	w, h, err := parseSize(*size)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	scenery, err := skyline.ParseScenery(*sceneryFlag)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	hud, err := skyline.ParseHUD(*hudFlag)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}
	if *summary {
		hud |= skyline.Summary
	}
	mode, err := term.ParseMode(*color, os.Getenv, isTerminal(stdout))
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}

	src, err := source.Open(context.Background(), rest[0], source.Options{Options: history.Options{Since: *since, Until: *until}, CloneTimeout: *cloneTimeout})
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	hist := src.History
	frames := replay.FrameCount(*duration, *fps)
	city := replay.Build(hist, src.Meta.Name, frames, *fps)
	city.SetScenery(scenery)
	city.SetHUD(hud)
	city.SetLayout(skyline.NewLayout(w, h))

	target := *frame
	if *summary {
		target = frames
	}
	if target != 0 && (target < 1 || target > frames) {
		printf(stderr, "repolapse: --frame must be between 1 and %d\n", frames)
		return 2
	}
	if *at != "" && !*summary {
		date := *at
		if len(date) > 10 {
			date = date[:10]
		}
		for f := 1; f <= frames && target == 0; f++ {
			city.Update(f)
			if cur := city.Current(); cur != nil && cur.Date >= date {
				target = f
			}
		}
		if target == 0 {
			printf(stderr, "repolapse: no frame at or after %s (the replay ends on %s)\n", date, hist.Commits[len(hist.Commits)-1].Date)
			return 1
		}
	} else {
		for f := 1; f <= target; f++ {
			city.Update(f)
		}
	}

	shown := target
	if *summary {
		shown = frames + 1 // the frames after the last show the summary
	}
	printf(stdout, "%s\n", term.Encode(city.Render(shown), mode))
	return 0
}

// parseSize reads "120x40".
func parseSize(s string) (w, h int, err error) {
	a, b, ok := strings.Cut(strings.ToLower(s), "x")
	if ok {
		w, err = strconv.Atoi(a)
		if err == nil {
			h, err = strconv.Atoi(b)
		}
	}
	if !ok || err != nil || w < 1 || h < 1 {
		return 0, 0, fmt.Errorf("--size must look like 120x40, not %q", s)
	}
	return w, h, nil
}

// repoName is what the header calls a repository: the name of its folder.
func repoName(path string) string { return source.DirName(path) }
