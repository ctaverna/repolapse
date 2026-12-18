# Design: seasons and traffic in the city

All code is in `internal/scene/skyline`.

## Season state (`season.go`)

```go
type season struct {
    set bool
    doy float64 // eased day of the year, 0 <= doy < 365
}
```

`updateSeason` runs after `updateSky`, from the date of `c.featured`. It moves `doy` toward the
day of the year of that date by at most `seasonDays` per frame, along the shorter way round the
year. Like the sky, the season is state advanced by `Update`; drawing reads it.

Weights, all functions of `doy`, each in 0..1 and smooth:

| Name | Peak |
|---|---|
| spring | day 110 (April) |
| summer | day 200 |
| autumn | day 290 |
| winter | day 15 and 355 |

A weight is a raised cosine of the circular distance to its peak, over a half width of about 91
days, then normalised so that the four add to 1. The colours are blended with these weights.

## Avenue and trees (`trees.go`, `layout.go`)

`Layout.Avenue` is the number of rows between the lowest floor and the street: 3 from 30 rows of
height, 2 from 24, otherwise 0. `Base = Ground - 1 - Avenue`, so the camera, which reads
`MaxFloors`, adapts by itself. `PlainLayout` has no avenue, so the plain output does not change.

`drawAvenue` fills those rows with a lawn colour blended from the four seasons (dimmer at night),
then draws a tree every `treeSpacing` columns. The trunk is on the row above the street; the crown
is `Avenue-1` rows high above it. Crown colour is a blend of the season colours; leaves fall off
cell by cell as winter comes, leaving `\|/` twigs with snow on top.

## Scenery options (`scenery.go`)

`Scenery` is a set of `Trees`, `Weather`, `Traffic`. `City.SetScenery` stores it and applies the
stored layout again, without the avenue when `Trees` is off. The commands parse `--scenery` with
`ParseScenery`.

## Particles (`particles.go`)

A fixed list of particles: `x`, `speed`, `drift`, `phase`. For a frame, the particle's row is
`(phase + speed*frame) mod sky rows`, its column `x + sin(...) * drift`. The kind and colour
follow the season weights; a particle with a rank above the weight-scaled count is not drawn.
They are drawn after the buildings and before the HUD, and keep the background of the cell.

## Header

The month name (three letters) is written in the header line below the date, before the
weekday and clock.

## Traffic (`traffic.go`)

```go
type vehicle struct {
    spawn int      // frame
    dir   int      // +1 right, -1 left
    truck bool
    color cell.RGB
    speed float64  // fraction of the street per frame
}
```

`applyUntil` calls `c.spawn(cm, frame)` for each commit. A vehicle is created when there are
fewer than `maxVehicles`, and no vehicle of the same direction is within `entryGap` (a fraction
of the street) of the entrance. The speed is `1 / framesFor(crossSeconds, fps)`. `Update` removes
vehicles whose progress is above 1. `Render` computes the column from the progress:
`x = progress*(W+len) - len` for right, reversed for left. The old fixed cars are removed from the
scenery.

A truck is a commit with at least `truckFiles` changes. Direction is from the count of `A` against
`D` in the changes of the commit.

## What is not done

- No tint of the sky colours (it would interact with the sky limits).
- Snow on the roofs is left for later: the roofs are drawn by their own code.
