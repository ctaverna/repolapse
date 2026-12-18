# Design: the terminal player

## Where it sits

```
cmd/repolapse (flags, terminal checks, loading line)
      │ builds City, then
      ▼
internal/out/player.Play(ctx, Options) ─► Result
      │ per frame: size ─► (SetLayout) ─► City.Update ─► City.Render ─► term.Encode ─► Out
      ▼
  keys, signals, clock, raw mode, Windows VT: all behind small interfaces
```

The player knows nothing about git or the plan. It gets a city that is ready, and the settings
of a replay.

## `internal/out/player`

```go
type Options struct {
    City    *skyline.City
    Frames  int            // frames of the replay (without the held ones)
    FPS     int
    Mode    term.ColorMode
    Out     io.Writer
    Size    func() (w, h int)       // read at every frame
    Keys    <-chan byte             // nil when there is no keyboard
    Now     func() time.Time        // time.Now by default
    Sleep   func(time.Duration)     // time.Sleep by default (or interruptible, see below)
    Prepare func() (restore func(), err error) // raw mode, Windows VT: may be nil
}

type Result uint8 // Finished, Quit, Interrupted

func Play(ctx context.Context, o Options) (Result, error)
```

- `Play` writes the enter sequence, then loops, then writes the restore sequence in a `defer`
  that also runs when the loop panics (the panic goes on after the restore).
- Enter: `ESC[?1049h` (alternate screen), `ESC[?25l` (hide cursor), `ESC[?7l` (no wrap),
  `ESC[2J`. Restore, in this order: `ESC[0m`, `ESC[?7h`, `ESC[?25h`, `ESC[?1049l`, and then
  `restore()` of `Prepare`. It is guarded by a `sync.Once`.
- The loop, for `f = 1 .. Frames+Hold` where `Hold = City.HoldFrames()`:
  1. Stop if `ctx` is done (Interrupted) or a key says to quit.
  2. Read the size. If it changed since the last frame: `City.SetLayout(NewLayout(w, h))` and
     write `ESC[0m ESC[2J`.
  3. `City.Update(f)` always.
  4. Draw when `now - start - (f-1)*period < 2*period`, or `f >= Frames` (the last and the held
     frames): write `ESC[H` + `Encode(Render(f))` in one `Write`.
  5. Sleep until `start + f*period`; the sleep is cut short by `ctx` or by a key.
- `start` is read when the loop begins, after the first layout is set.
- A write error ends the loop with that error (after the restore). A closed pipe (EPIPE) is
  reported as a quiet end, not an error message.
- Keys: `q` and `Q` quit (Quit); `0x03` quits (Interrupted). Everything else is ignored, Esc
  included, because arrow keys begin with it.

## Keys, raw mode, signals (in `cmd/repolapse`)

- `term.MakeRaw(fd)` on the input if it is a terminal; its restore is part of `Prepare`. Raw mode
  turns off `ISIG`, so Ctrl+C arrives as byte `0x03`.
- A goroutine reads one byte at a time from the input into `Keys`. It is not stopped when the
  player ends (it is blocked in a read); the process exits right after.
- `signal.NotifyContext(ctx, SIGINT, SIGTERM)` gives the context. On Windows only `os.Interrupt`.
- The size comes from `term.GetSize(int(out.Fd()))`; on error, 120×40.

## Windows

`vt_windows.go` turns on `ENABLE_VIRTUAL_TERMINAL_PROCESSING` on the output with
`golang.org/x/sys/windows` and returns a function that puts the old mode back. Elsewhere
`vt_other.go` does nothing. Both are in `cmd/repolapse` and are called from `Prepare`.

## The command

`repolapse [flags] REPO`:

1. If `--plain` or the output is not a terminal: plain, as now.
2. Else: load the history (with the loading line on stderr), build city and layout from the
   size, set the name, `--color`, `Prepare`, and call `Play`.
3. After `Play`, print the summary line to the output. Exit 0 (Finished, Quit) or 130
   (Interrupted).

`--color` is shared with `snapshot`.

## Tests

| Level | What |
|---|---|
| Player, fake clock | frame count and time: `Frames` drawn frames take `Frames × period` of fake time; held frames show the summary; order of enter and restore sequences |
| Skipping | a clock that makes every write cost three periods: most frames skipped, but the last frame and the held frames are drawn, and the final picture equals that of an unhurried run |
| Restore | ends with the restore sequence after: normal end, `q`, Ctrl+C key, context cancelled, write error, panic in a frame (recovered by the test) |
| Keys | `q`, `Q`, Ctrl+C; other keys ignored; no keys channel |
| Resize | sizes change during the replay, to tiny and back: every written picture has the size of its moment, no panic |
| Colour | each mode gives the right escape sequences; none gives none |
| Command | `--color` parsing and errors; plain when not a terminal; summary line |
| End to end | with `script` (a pseudo-terminal) on macOS and Linux, when available: run a short replay and check the start and end sequences and the number of pictures |
| Cross build | `GOOS=windows`, `linux`, `darwin` with `CGO_ENABLED=0`, and `go vet` for each |

## Risks

- A terminal that does not support the alternate screen: nothing to do; the sequences are
  standard.
- Raw mode left on if the process is killed with SIGKILL: not avoidable; the shell usually
  resets it, and `reset` or `stty sane` does.
- Writing a whole frame in one `Write` to a slow terminal blocks; the skipping rule bounds the
  lateness.
