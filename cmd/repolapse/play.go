package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"github.com/ctaverna/repolapse/internal/out/player"
	tcolor "github.com/ctaverna/repolapse/internal/out/term"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/source"
)

// exitInterrupted is the exit code of a process stopped by Ctrl+C.
const exitInterrupted = 130

// fallbackSize is the size used when the terminal does not say.
const fallbackW, fallbackH = 120, 40

// runPlay plays the replay in the terminal.
func runPlay(repo string, opts source.Options, pacing replay.Pacing, fps int, colorFlag string, look replay.Look, out *os.File, stderr io.Writer) int {
	mode, err := tcolor.ParseMode(colorFlag, os.Getenv, true)
	if err != nil {
		printf(stderr, "repolapse: %v\n", err)
		return 2
	}

	loading := isTerminal(stderr)
	if loading {
		printf(stderr, "repolapse: reading the history of %s…", repoName(repo))
	}
	src, err := source.Open(context.Background(), repo, opts)
	if loading {
		printf(stderr, "\r\x1b[K") // erase the line
	}
	if err != nil {
		return loadFailed(stderr, err)
	}
	defer func() { _ = src.Close() }()
	if loading {
		reportFilter(stderr, src.Filtered)
	}
	hist, name := src.History, src.Meta.Name
	if err := look.Check(hist); err != nil {
		return loadFailed(stderr, err)
	}

	resolved := pacing.Resolve(hist, fps)
	if loading {
		reportPacing(stderr, resolved)
	}
	scn := look.Build(hist, name, resolved.Timing, fps)

	in := os.Stdin
	interactive := term.IsTerminal(int(in.Fd()))
	var keys <-chan byte
	if interactive {
		keys = readKeys(in)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	res, err := player.Play(ctx, player.Options{
		Scene: scn, Frames: resolved.Frames, FPS: fps, Mode: mode, Out: out, Keys: keys,
		Size: func() (int, int) { return terminalSize(out) },
		Prepare: func() (func(), error) {
			undoVT, err := enableVT(out)
			if err != nil {
				return nil, err
			}
			var old *term.State
			if interactive {
				// Raw mode: no echo, no waiting for a line, and Ctrl+C arrives as a key.
				if old, err = term.MakeRaw(int(in.Fd())); err != nil {
					undoVT()
					return nil, err
				}
			}
			return func() {
				if old != nil {
					_ = term.Restore(int(in.Fd()), old)
				}
				undoVT()
			}, nil
		},
	})
	if err != nil {
		if !isBrokenPipe(err) { // a closed pipe is not worth a message
			printf(stderr, "repolapse: %v\n", err)
		}
		return 1
	}

	switch res {
	case player.Interrupted:
		return exitInterrupted
	case player.Finished:
		printf(out, "%s\n", replay.Summary(name, scn))
	}
	return 0
}

// terminalSize reads the size of a terminal.
func terminalSize(f *os.File) (int, int) {
	w, h, err := term.GetSize(int(f.Fd()))
	if err != nil || w < 1 || h < 1 {
		return fallbackW, fallbackH
	}
	return w, h
}

// readKeys reads the keyboard one byte at a time. It runs until the input
// ends, which for a terminal is when the process does.
func readKeys(in io.Reader) <-chan byte {
	ch := make(chan byte, 16)
	go func() {
		defer close(ch)
		buf := make([]byte, 1)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				select {
				case ch <- buf[0]:
				default: // nobody is listening: drop it
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}
