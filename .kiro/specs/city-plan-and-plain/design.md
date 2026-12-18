# Design: building plan, city simulation and `--plain` output

## Data flow

```
history.History ──► plan.Build ──► plan.Plan ──┐
        │                                      ▼
        └──────────► skyline.New(plan, history, fps) ──► City
                                                          │ Update(frame)
                                  schedule.Frames ────────┘
                                                          ▼
                                                    plain.Write(w, city, schedule)
```

## Packages

### `internal/plan`

```go
type Plan struct {
    Names     []string // building names, in display order
    Districts []string
    Labels    []string // static labels
    // unexported: tree map, self map, group meta, lookup cache
}

func Build(h *history.History, target int) *Plan
func (p *Plan) Lookup(path string) int           // building id, never fails (fallback: last)
func (p *Plan) Member(path string, bid int) string // sibling inside a group building
```

- Peaks: one pass over initial files and commits, maintaining `sub[dir]` and `direct[dir]` counts
  and a `dirty` set sampled every `max(1, n/400)` commits.
- Threshold search: start at `T = total`, divide by 1.12 each step; score `|n-target|` plus a
  penalty of 100 outside 12..30; stop when `n > 34`. Keep the best.
- Every `map` iteration that affects output goes through a sorted slice.
- Directory keys are slash-separated strings, as git prints them.

### `internal/scene`

```go
type Scene interface {
    Update(frame int)
    Render(g *cell.Grid) // defined in the rendering spec; not implemented here
    Plain(w io.Writer)
}
```

Only `Update` and `Plain` are used in this scope. `cell.Grid` is a placeholder type until the
rendering spec.

### `internal/scene/skyline`

- `Schedule(commits []history.Commit, frames int) []int`: port of `frame_schedule`.
- `City`: buildings, `files` set, per-author `counts`, `scale` and `scaleTarget` as `int` hundredths,
  `applied`, `events`.
- `Building`: `ID`, `Name`, `Files`, `State`, `T0`, `Members map[string]int`, `lead string`.
- `Update(frame)`: `applyUntil(schedule[frame-1], frame)` then `updateScale(maxFloors)`.
- `NICE`: values `{1,1.2,1.5,2,2.5,3,4,5,6,8} × 10^e`, integers only, sorted, `e` in 0..8.
- Scale rule: `step = 1.05` if overflow ≤ 1.05, else `min(1.12, 1.05 + (overflow-1.05)/2)`;
  `step = min(step, max(1.05, sqrt(target/scale)))`; quantum 25 below 400, else 100; new scale is
  at least `scale + quantum`, capped at the target.
- Floors: `(files*100 + scale - 1) / scale` in integers.
- `maxFloors` for plain mode comes from the 120×40 layout: `base - top`, with `base = H-2-2-1` and
  `top = max(top_area+2, board_n+3)`. Compute it from named constants, and test the value (it must
  match the reference so the plain output matches).

### `internal/plain`

`Write(w io.Writer, c *skyline.City, sched []int)` runs the loop `Update(f)` then prints the
frame block; at the end prints the summary. It is the only place that knows the text format.

## Camera: how the zoom is seen (input for the rendering spec)

The reference program showed a caption ("camera pulling back") while the scale changed. That is
telling, not showing, and it is dropped. `City` offers `Zooming()`, `ZoomFrom()`, `ZoomProgress()`
and `Scale()` so that the renderer can make the zoom visible by itself:

- all buildings shrink together, by the same factor, from one frame to the next;
- fixed reference marks (street, floor ticks or a faint grid) keep their size on screen while the
  buildings change relative to them, or rescale with the same factor, so the eye reads a camera move;
- heights drawn with partial blocks, so a pull-back is not a jump of whole rows.

The logical scale stays discrete (quarters below 4, whole numbers above) because the plain output
promises exact floors. A smoother continuous view value for drawing is a rendering decision.

## Deliberate differences from the reference
- No "camera pulling back" caption; see the camera section above.
- `Update` and `Render` are separate; the reference mutates animation state while drawing.
- Random generator: a seeded Go generator, not Mersenne Twister. Not used in this scope.
- Set order: explicit sort, so output is stable across runs. The reference may differ in building
  order when two weights tie; the golden files fix the Go order.

## Testing

| Level | What |
|---|---|
| Unit | `Schedule` (length, monotone, last = n, first ≥ 1, bonus cap); `NICE`; scale steps |
| Property | on generated repos from `internal/testrepo`: sum of building files = `ls-tree` count; scale never decreases; step ≤ 25%; floors = ceil; authors = shortlog; each path in exactly one building |
| Golden | plain output for 2 or 3 small deterministic repos, committed under `testdata/` |
| Integration | env var `REPOLAPSE_TEST_GO_REPO`: run `--plain` on Go 1972–2012 and check totals; optionally pipe to `check_plain.py` when `REPOLAPSE_CHECK_PLAIN` points to it |
| Parity | for the small repos, a golden produced once by the reference program; compare building names and floors |

No Python in CI. Goldens from the reference are generated once and committed.

## Risks

- Tie-breaking differences between Python sets and Go sorts change building order. Mitigation:
  goldens fix the Go order; the checker only requires the totals.
- Integer rounding in the scale step must match the reference, or `check_plain.py` rejects a
  25% step. Mitigation: property test on the step.
- Memory for very large histories: all changes are in memory (known limit, documented).
