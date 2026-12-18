# Design: drawing the skyline

## Data flow

```
history ─► plan ─► City.Update(frame) ─────────────────────► City (state)
                        ▲ SetLayout(w, h)                       │
                                                                ▼
                                           skyline.Render(city, frame, layout) ─► cell.Grid
                                                                                     │
                                                       term.Encode(grid, colorMode) ─┘─► string
```

`Update` owns every piece of state that changes over time. `Render` only reads.

## Packages

### `internal/cell`

```go
type RGB struct{ R, G, B uint8 }
type Cell struct { Rune rune; FG, BG RGB }
type Grid struct { W, H int; Top int; Cells []Cell }   // Top: clipping row

func NewGrid(w, h int) *Grid
func (g *Grid) Put(x, y int, r rune, fg RGB, bg *RGB)    // bg nil: keep the background
func (g *Grid) Text(x, y int, s string, fg RGB, bg *RGB) int   // returns the next x
func (g *Grid) Fill(x, y, w, h int, bg RGB)
func Lerp(a, b RGB, t float64) RGB
func Scale(c RGB, k float64) RGB
```

Widths come from `github.com/mattn/go-runewidth` (pinned version). A wide rune takes its cell and
the next one (which holds a zero rune and is skipped by the encoder).

### `internal/out/term`

```go
type ColorMode uint8 // TrueColor, ANSI256, ANSI16, None
func Detect(env func(string) string, isTerminal bool) ColorMode
func Encode(g *cell.Grid, mode ColorMode) string
```

- One style sequence per run of equal (fg, bg); styles are cached by key.
- 256-colour reduction: nearest of the 6×6×6 cube and the 24 greys, by squared distance in RGB.
- 16-colour reduction: nearest of the 16 standard colours.
- `None`: runes only, no sequences.
- Rows are separated by `\r\n`, with none after the last.

### `internal/scene/skyline`: state added to `Update`

Per building: `Shown float64` (animated height in floors), `X float64` (left edge), `Crane bool`,
`Lit map[uint32]Window` (window key → frame, colour, kind). City: `Slot float64` (width of a
slot), `SkyHour`, `Sun [2]float64`, `Featured int` (index of the commit shown), `Layout Layout`.

- `SetLayout(Layout)` replaces `SetMaxFloors`: the layout sets the number of floors that fit and
  the geometry.
- `Update(frame)` now does, after the work it already does: re-lay-out buildings, ease heights and
  positions, age lit windows, choose the featured commit, advance the sky.
- Easing constants (height 0.45 per frame, position 0.35, slot narrowing 0.94 or 0.85 and
  widening 1.015) are named constants, so they can be tuned in one place.

### Sky

The reference showed the sky of the last commit of the frame, which strobes when a frame applies
a dozen commits made at all hours. The design keeps the reference's idea and tightens it:

- The sky has its own clock (`SkyHour`) that runs towards the time of day of a commit just ahead
  of it, never faster than the limit on luminance change allows (R3.2).
- Night and noon have constant colour, so the sky crosses them at once; dawn and dusk take about a
  second.
- The clock never runs backward while the replay plays (the reference stepped back when a commit
  was slightly behind, which made it dither). A target less than six hours behind is waited for.
- The commit shown in the ticker is, among those applied in the frame, the one whose time of day
  best matches the sky.
- Sunrise and sunset move gradually from one season to the next, by at most 0.1 hours per frame.
- A table of sky colours by hours from sunrise or sunset (zenith and horizon) is interpolated.
- The limit is a constant (`skyLimit = 8`); the reference used 10 and still flickered a little.
  The Go-history test measures the real maximum and the flips (R3.3).

### Zoom: what makes the pull-back visible

The logical scale is discrete (see `docs/algorithms.md`), but drawing is not tied to it.

1. **Sub-row heights.** A tower is drawn with `files * 100 / scale` floors as a float; the top row
   is a partial block (`▁▂▃▄▅▆▇█`). A pull-back of 5% to 12% per frame becomes a smooth shrink.
2. **Reference cue (chosen by comparing three prototypes as pictures).** A grid of faint dashed
   lines across the sky at round numbers of files, plus a ruler of ticks (with numbers when
   there is room) beside the first tower. Both use the same lines: a line at `k` files stands
   `k * 100 / scale` rows above the street, so it sinks toward the street as the scale grows,
   exactly as a tower of `k` files does. Levels (every 5, 10, 20, 50, ...) cross-fade when
   their lines get closer than three rows. The cue is drawn behind the towers. A ghost frame of
   the previous view and a ruler alone were tried and dropped: the first was too faint behind the
   towers, the second too far from the action.
3. The cue fades with `ZoomProgress()`: in at the start, out some frames after arrival.

### Render order

sky gradient → stars → sun or moon → zoom cue → buildings (clipped under the header) → street,
cars, labels and districts → header → billboard → ticker → (last frame) summary.

### Layout

`NewLayout(w, h)` already gives the rows. For smaller screens: no large date below 98×30; the
billboard shrinks to `max(3, min(10, h-20))` lines; below 40×14 a single message.

## Testing

| Level | What |
|---|---|
| Unit | `cell` clip and width; `Lerp`; encoder runs, modes, no trailing newline; colour reduction values |
| Purity | `Render` twice gives equal grids; city state snapshot (deep copy) equal before and after `Render`; `Update` 1..n with and without `Render` in between gives equal frame n |
| Sky | on synthetic and Go histories: max luminance step, flips per 12 frames |
| Zoom | no "camera" or "pulling" text; unchanged buildings never grow in height during a pull-back; cue stays under 15% of cells |
| Size matrix | 1×1, 10×5, 40×14, 80×24, 120×40, 200×60, 300×100: no panic, header and ticker present when big enough |
| Golden | two small repositories, three frames each: text plus FNV hash of the colours; `-update` to rewrite |
| Benchmark | `Update + Render + Encode` at 120×40 and 200×60 |

## Risks

- Look is subjective: each visual task ends with `snapshot` images for review before the next.
- Cell width of box and block characters differs between terminals; the design uses only
  characters in the Block Elements and Box Drawing ranges that are single width.
- Sub-row blocks need a font with the eighth-block glyphs; fall back to whole blocks when colour
  mode is `None`.
- Moving animation state into `Update` makes `Update` depend on the layout: a resize mid-replay
  must re-lay-out without a visible jump (positions ease toward the new slots).
