# Design: territory map

## One style, two shapes

`treemap` and `petri` are one package, `internal/scene/territory`, with a `Shape` field (`blocks`
and `colony`). They
share the state (files, tiles, authors, ages, vitality), the scale, the easing of the map, the
header, the labels and the plain output. Only two parts differ:

| Part | `blocks` | `colony` |
|---|---|---|
| Where a tile goes | next slot in the territory's rectangle | a free edge site of the colony |
| Edge | 1 dark pixel around each rectangle | 1 empty site between colonies, rim by vitality |

A separate style would copy all the shared parts and let them drift apart. Two names in `--style`
keep the choice simple for the user, as one list of looks.

## Replay with more than one scene

`internal/replay` is built around `*skyline.City`. A first task puts an interface between them,
with no change to the skyline's output:

```go
// in internal/scene
type Scene interface {
    Update(frame int)
    Render(frame int) *cell.Grid
    SetSize(w, h int)
    HoldFrames() int
}
```

The summary text (`replay/summary.go`) is built from the history and the counts of authors and
files, which both scenes can give through a small interface defined next to it, so that `scene`
does not import `replay`.

`replay.New` takes the style and builds the right scene. `skyline.City` gets a thin adapter for
`SetSize` (it builds its `Layout` and sets scenery and panels as `Replay.SetSize` does now).
`replay.Replay.City()` stays for the skyline-only callers (`stats`, plain output of the city) and
returns nil for another style; those callers are checked.

The schedule (`skyline.Schedule`) and the author colours (`authorColors`) move to a place both
scenes can use, or are exported from `skyline`; the choice is made in the task, by the smaller
change.

## State

```go
type file struct {
    group   int     // territory (plan group)
    author  int     // index into the author colours
    touched int     // index of the commit that last added or changed it
    born    int     // index of the commit that added it
    day     float64 // history day of touched, for the fade
    site    int     // colony site, -1 for blocks
}

type group struct {
    files    []string // in order of birth: the order of the tiles in blocks
    vitality float64
    lastDay  float64  // day vitality was last decayed to
    recent   map[int]float64 // decayed touches per author, for the tint
    dead     []deadTile      // tiles left dark for a few frames
}
```

History days come from `Commit.Date`. The decay is applied lazily: when a group is touched, and
for all groups once per frame before drawing, `v *= 0.5^((day-lastDay)/30)`.

The vitality scale (R3.2) is computed in `New` by one pass over the history with the same rules,
without drawing: the 95th percentile of the values seen after each commit, over the groups that
exist then. It is a constant of the replay, like the calendar's busy-day scale.

## Scale

One integer `level` walks a list of tile sizes and only grows: 4×4 with a 1-pixel gap, 3×3 with
a gap, 3×3, 2×2, 2×1, 1×1, then 1×1 standing for 2, 4, 8, ... files (`per`). Each step takes
about half the area of the one before, or less, so that a pull-back never shrinks the map to a
quarter at once.

The needed area at a level, in pixels:

- blocks: per territory, `(q+2)*(q+4)` with `q = sqrt(cells * px * py)`, `px`, `py` the distance
  from a tile to the next, the `+2` for the edge and the `+4` for the label row; summed. Only
  living files count. The split never cuts a side thinner than one tile with its edge (and its
  label row, across rows). If at the target size some territory has fewer places than tiles,
  the size grows by 10% up to the whole map area, then the level grows.
- colony: the box around living sites, in sites, converted to pixels at the level.

`Update` raises `level` while the needed area is over 90% of the map area (R4.3). The map's size
on screen (`rw`, `rh`, in pixels, floats) eases toward the needed area times 1.2, at the aspect of
the map area, capped to it, by 15% of the distance per frame. `SetSize` sets them straight to the
target.

The pixel grid is `w` by `2*(h-1)`: row 0 is the header. The map is centred; its top is on an even
pixel row so that label rows are whole cell rows.

## Blocks layout

Ordered binary split, the treemap that keeps order: the living territories in plan order, with
their needed areas as weights, are cut in two at the point where the two halves weigh most
nearly the same, along the longer side of the rectangle (pixels are square), and each half is
cut again. Sizes are rounded to whole pixels at each cut.

Inside a rectangle: the last column and row are background (the edge). The first whole cell row
inside is the label row, drawn as text on the label colour. Tiles follow in rows from the left,
in order of birth of their file, at the pitch of the level. Tiles that do not fit while the map is
still easing are not drawn.

## Colony layout

The plane is a lattice of sites, 1.5 times as wide as high, with 1.8 sites for each file of the
most files the history has at once (read in one pass in `New`). Seeds come from the ordered split
of the plane by the mean size of each group: each seed is the centre of its cell of the split.
Nothing of this split is drawn.

A new file of group `g`:

1. If `g` has a tile of a deleted file still holding a site, the new file takes that site.
2. Else it takes the free site next to the patch (a 4-neighbour of a site of `g`) with the lowest
   `d * (1 - b/2 + b*smooth(site)) + 0.6*hash(site)`, `d` the distance from the seed, `smooth` a
   value noise on cells of 5 sites, `b` = 0.9. A site that has a site of another group within one
   step is not free for `g` (R5.2).
3. Else (the first file, or a colony hemmed in) the best free site on the smallest ring around the
   seed that has one.
4. Else it waits in a list and is placed when sites are freed.

Edge sites are kept per group in a set and checked when read, so that a new file costs the size
of the edge, not of the patch. Freeing a site puts the free sites around it back in the sets of
the colonies next to them. Living sites are counted per row and column, which gives the box of
the living sites without a scan.

Drawing: the view has a scale in pixels per site (up to 4) and a centre in sites. The target
scale fits the box plus a margin of 2 sites into 94% of the screen; while the replay runs the
scale only moves down, by 15% of the distance a frame, and the centre eases the same way;
`SetSize` puts both straight on the target. Each pixel takes the site under its centre, or, below
one pixel per site, the living site touched last in the box it covers. Edge sites of a group with
vitality `v` get `Lerp(colour, white, 0.45*v*(0.75+0.25*sin(2*pi*t/2s)))`, `t` = `frame/fps`.

Labels sit on the cell row of the centre of the group's living sites, centred on it, up to twice
the colony's width (`sqrt(files)*scale`), largest colonies first, never over another label.

## Colours

- Background near black (`#0c0f16`), territory floor a dark grey (`#16191f`), label bar a lighter
  dark grey, header as the city's header.
- Fade (with the `fade` scenery): `Lerp(dull(author), author, exp(-age/T))`, `T` = 180 days of
  history; `dull` is the colour with 90% grey of the same brightness, at 60% brightness, so a
  tile untouched for a year is mostly grey.
- Flash: added `Lerp(c, white, 0.75*(1-k/n))`, changed `0.4*(1-k/n)`, for `n` frames (0.4 s).
- Deleted: a dark red tile for 6 frames.
- Tint of the label bar (blocks): `Lerp(bar, author, 0.35*v)`, `author` the one with the most
  decayed touches in the group.

## Plain output

`internal/plain` gets a second writer for the territory styles, chosen by the style; the
city's writer and its format are left as they are. Geometry: the city's plain size (120 by 40).

## Web player

`webapi.StyleMosaic` and `webapi.StyleColony`; `Switches` returns `header` and `summary` for
them; `LoadWith` builds the replay with the style. The page already sends `style=`. The page's
list of characters (`runes_test.go` and the web painter) gets `▀`, `■` and the label characters,
if any are new.

## Files

```
internal/scene/scene.go            Scene interface (extended)
internal/scene/territory/
    territory.go                   Map: New, Update, state, vitality
    scale.go                       levels, needed area, easing
    blocks.go                      ordered split, tile slots
    colony.go                      lattice, seeds, edge sets, placement
    render.go                      pixels to half blocks, labels, header
    hudopts.go                     ParseHUD for this style
internal/replay/replay.go          style, Scene instead of *City
internal/plain/territory.go        plain writer
cmd/repolapse/main.go, snapshot.go --style
internal/webapi/webapi.go          styles, switches
```
