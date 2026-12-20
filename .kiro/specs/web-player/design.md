# Design: the web player

## Data flow

```
 ?src=https://…/x.json.gz ─ fetch ─┐
 file chooser or drop ─────────────┴─► bytes ─► repolapse.load ─► histfile.Decode ─► history
                                                                                       │
                                                       plan.Build ─► skyline.City ◄────┘
                                                                        │ Update(f) at each frame
 page: timer, seek, resize ──► repolapse.render(step, buffers) ◄────────┘ Render(step) ─► cell.Grid
                                       │
                                       ▼  runes (uint32), fg, bg (3 bytes per cell)
                              canvas painter (player.js)
```

## Files

```
web/
  index.html      page, controls, CSP
  player.js       loading, timing, seeking, painting, controls
  style.css       layout, colours of the controls (light and dark)
  test/           Node tests of the painter and the timing (no browser)
cmd/repolapse-web/
  main.go         //go:build js && wasm: the interface of R5
internal/replay/
  replay.go       what the terminal and the web both need (below)
scripts/build-web.sh   builds web/ + repolapse.wasm + wasm_exec.js into a folder
```

Nothing is committed that is built: the wasm module and `wasm_exec.js` are made by the script.

## `internal/replay`

The terminal player and the web player must decide the same things. Today they are in
`cmd/repolapse` and `internal/out/player`. They move to one small package, which both use:

```go
type Replay struct { /* city, frames, fps, size, applied */ }

func New(h *history.History, name string, duration float64, fps int) *Replay
func (r *Replay) FrameCount(duration float64, fps int) int   // today's frameCount
func (r *Replay) Steps() int                                  // frames + held frames
func (r *Replay) SetSize(w, h int)
func (r *Replay) Grid(step int) *cell.Grid                    // moves the city to step, then draws
```

- `Grid(step)` calls `City.Update` for every frame from the last one applied up to `step`, so that
  the city moves at every frame, drawn or not. If `step` is before the last one applied, it makes a
  new city and updates it from frame 1: the city eases from frame to frame, so it cannot go back.
  Seeking back therefore costs one pass over the frames; a test measures it on a large history.
- A size change calls `SetLayout` and keeps the frame, as the terminal does.
- The terminal player keeps its own timing and key handling; it uses `Replay` only to build the
  city and to find the number of steps. The change is small and is covered by the existing tests,
  which must pass unchanged.

## The wasm interface (`cmd/repolapse-web`)

A global `repolapse` object, set before the page's script runs. Functions return `{ok: …}` or
`{error: "message"}`, never throw, so Go's panic handling stays on the Go side (a `recover` in each
function turns a panic into an error).

| Function | Arguments | Result |
|---|---|---|
| `load(bytes, {duration, fps})` | `Uint8Array`, options | `{name, url, commits, authors, files, anonymized, steps, fps}` |
| `setSize(cols, rows)` | numbers | `{}` |
| `render(step, runes, fg, bg)` | step from 1; a `Uint8Array` of `4·cols·rows` bytes for the runes (little-endian `uint32`), two `Uint8Array` of `3·cols·rows` | `{cols, rows}` |
| `summary()` | none | the summary line, for the text alternative |

`js.CopyBytesToJS` fills the three arrays; the page allocates them once per size. Cells with rune 0
(the second half of a wide character) are sent as 0 and skipped by the painter.

`load` reads the bytes with `histfile.Decode`, which already limits the size and understands gzip.
`fetch` gives the bytes; there is no streaming in the first version (decoding from a stream is a
later improvement, if the measure in task 2 asks for it).

## The painter (`player.js`)

- Cell size: measured once from the font (`measureText` of a wide letter, and the line height),
  with the page's monospace stack. The canvas is `cols·cw × rows·ch` CSS pixels, drawn at
  `devicePixelRatio`.
- Backgrounds first: runs of equal background are filled as one rectangle per run.
- Block characters (`U+2580`–`U+259F`) are a table from rune to a list of rectangles in a cell,
  as fractions: `▀` is the top half, `▖` the lower left quarter, `▁`…`▇` the eighths, and so on.
  The table is data, tested against the list of block characters the skyline uses, which a Go test
  extracts from the drawing code so that a new character cannot be forgotten.
- Other characters are drawn with `fillText` at the origin of their cell, with the font for that
  character; a wide character is drawn in the first of its two cells.
- Only cells that changed since the previous picture are painted when the size is the same. A full
  repaint happens on resize.

## Timing

`requestAnimationFrame` drives the loop; the step for a time `t` is `floor(t·fps)+1`. At each
loop, the page asks `render` for the step it should show; when the step jumped by more than one,
`Replay.Grid` updates the city through the steps in between without drawing them. A tab in the
background stops the loop, and on return the replay continues from the step for its elapsed time
(the clock is kept, not the frames). Pause stores the elapsed time.

## Page

- Controls: play/pause, restart, a range input for the step, the time as `m:ss / m:ss`, full screen.
  They are real `<button>` and `<input type=range>` elements, so the keyboard and screen readers
  work with no extra code.
- The summary line goes in a visually hidden element with `aria-live=polite`, set when the replay
  ends and on load.
- `prefers-reduced-motion`: after load, seek to the last step, draw it, stay paused.
- `?embed=1`: adds a class to the body that hides the chrome. The end message is
  `parent.postMessage({type: "repolapse-ended", name}, "*")`: it carries no data from the file but
  the name, which the parent already knows.
- CSP (a `<meta>` tag, since Pages sets no headers):
  `default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; connect-src https: 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'`.

## Where it lives and how it is published

The source is in this repository (`web/`, `cmd/repolapse-web`), so that the player and the format
change together. The release workflow runs `scripts/build-web.sh` and publishes the folder to the
Pages of this repository, under `/play/`. The gallery page is on the project site; its files are in
the gallery repository, and it links to `…/play/?src=<address of the file>`. `raw.githubusercontent.com` answers
with the header that allows a page on another site to read it, so no copy of the files is needed.

Enabling GitHub Pages for the repository is a setting of the owner; the task that needs it says so.

## Testing

- Go (runs everywhere): `replay.Grid(step)` for a jump equals the same step reached one frame at a
  time; seeking back equals a fresh run; the terminal's pictures do not change (existing golden
  tests); a test of the web interface functions with `GOOS=js GOARCH=wasm` under Node using
  `go_js_wasm_exec` where it is installed, skipped otherwise.
- Node (no browser): the block table against the list from Go; the painter against a fake canvas
  context that records calls, for a small grid; the time-to-step arithmetic; the address checks.
- By eye: screenshots of the page with the browser tool, for two histories and two sizes, light and
  dark, and the same frame as `repolapse snapshot` for comparison.
- Measures: load time and frame time of the Go history, in Node and in the browser, written in
  `docs/` once known.

## Measures (task 2.3, Node, Apple silicon laptop)

The Go history, 69 615 commits, 3 019 authors, 4.5 MB gzipped:

| What | Time |
|---|---|
| wasm module | 5.2 MB, 1.4 MB gzipped |
| `load` (decode, plan, city) | 1.4 s |
| first picture, 120×40 | 3 ms |
| a picture, frame after frame | about 0.5 ms each |
| jump to the last step | 0.5 s |
| seek back (new city, then forward) | 0.5 s |
| memory of the process | 253 MB |

The limits of R9 hold with a wide margin, so decoding from a stream is not needed in the first
version, and the gallery limit stays at about 5 MB gzipped. Seeking back is dominated by building the
plan again; if it feels slow in the browser, the plan can be kept between resets.
