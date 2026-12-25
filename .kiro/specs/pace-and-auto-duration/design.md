# Design: calendar pace and automatic duration

## Data flow

```
 --pace, --duration ──► replay.Pacing {Pace, Duration, AutoDuration}
                              │
 source.Open ──► history (after --since/--until and path filters)
                              │
                              ▼
            Pacing.Resolve(history, fps)  ──►  Resolved {Timing{Frames, Pace}, Seconds, AutoDuration, AutoPace}
                              │                                   │
                              │                                   └─► the line of R6.1, Info of the web API
                              ▼
            Look.Build(h, name, Timing, fps) ──► Timing.Schedule(commits)
                                                   ├─ commits: skyline.Schedule      (unchanged)
                                                   └─ time:    skyline.ScheduleTime  (new)
```

The history is read, windowed and filtered as today. Resolving happens once, after that, and gives a
`Timing` that holds a number of frames and one of two paces, never `auto`. Everything below the
resolve step works on that and does not know about `auto`. A `Replay` keeps its `Timing`, so a
change of look rebuilds the scene without resolving again.

## Where the code goes

- `internal/scene/skyline/schedule.go`: `Schedule` keeps its signature and its result. Its second
  half, the loop that turns the start of each commit into a count per frame, moves into
  `place(starts []float64, total float64, frames int) []int`, which `Schedule` calls with the same
  numbers in the same order, so the result is the same to the last bit (see task 1).
- `internal/scene/skyline/schedule_time.go` (new): `ScheduleTime(commits, frames) []int` and the
  helpers of the cap. It is next to `Schedule` because the treemap and the petri dish already take
  their schedule from this package.
- `internal/replay/timing.go` (new): `Pace`, `ParsePace`, `Pacing`, `Timing`, `Resolved`,
  `AutoSeconds`, `AutoPace`, and the constants. Standard library and `history` only.
- `internal/replay/replay.go` and `look.go`: `Build`, `Look.Build` and `New` take a `Timing` where
  they take a number of frames today. `Timing{Frames: n}` has the zero `Pace`, which means
  `commits`, so the callers that do not care (the tests, the benchmark) change by one word.
  `Replay.SetTiming(Timing)` rebuilds the scene for the web player. `FrameCount` stays.
- `cmd/repolapse`: `paceFlags(fs)` next to `dateFlags` and `lookFlags`, used by the replay and
  `snapshot`; `runPlay`, `runPlain` and `runSnapshot` call `Resolve` where they call `FrameCount`.
- `internal/webapi`, `cmd/repolapse-web`, `web/logic.js`, `web/player.js`: the two parameters, the
  rule for old links with `t`, and the choices of the options panel.

The callers of the schedule today are `cmd/repolapse/play.go` (`FrameCount`, then `look.Build`),
`cmd/repolapse/snapshot.go` (same), `cmd/repolapse/main.go` (`runPlain`, which also calls
`replay.Build` and `plain.WriteMap`), `internal/replay/look.go` and `replay.go` (`Schedule`),
`internal/webapi/webapi.go` (`FrameCount` and `replay.New`), and, in tests and the benchmark,
`skyline.New(..., skyline.Schedule(...), ...)` directly. Those direct calls are not touched: they pass
a schedule to the scene, which is not changed.

## The time schedule

`ScheduleTime(commits, frames)` returns what `Schedule` returns, by this rule.

1. `n = len(commits)`. WHEN `n == 0`, return nil. `frames` below 1 is 1.
2. The gaps. For `i < n-1`, `gap[i] = max(0, float64(CTime[i+1]) - float64(CTime[i]))`. The
   subtraction is done on floating point numbers, so it cannot overflow; it is exact for times
   within ±2^53 seconds, far beyond any real date. The silences are the gaps above zero; call their
   number `m` and their sum `G`.
3. WHEN `m == 0`, return `Schedule(commits, frames)`: there are no dates to follow.
4. The level of the cap. The share is `max(minStillShare, stillMeanFactor / m)`, 2% and 4. To keep
   every comparison exact, the code holds 2% as its inverse, `minStillDiv = 50`, and the share as a
   fraction `q / p` of integers: `4 / m` WHEN `m < 4 · 50` (`m < 200`), otherwise `1 / 50`. At
   `m = 200` both give 1/50, so the share has no jump.
   - WHEN `m <= 4`, there is no cap (the share would be 1 or more): `L` is infinite.
   - Otherwise sort the silences, ascending, with `pre[k]` the sum of the first `k` of them, added
     from the smallest. For `c = 0, 1, …` while `p - q·c > 0` (the number of silences cut), take
     `L = q · pre[m-c] / (p - q·c)` and stop at the first `c` for which the `(c+1)`-th largest
     silence is not above `L`. WHEN that is `c = 0`, no silence is above the share and nothing is
     cut (`L` infinite). Otherwise every silence above `L` is cut to `L`.
   - Why it is right: with `c` silences cut to `L` and the others as they are, the total is
     `T = pre[m-c] + c·L`, and the condition `L = (q/p) · T` gives `L = q · pre[m-c] / (p - q·c)`.
     The function `f(L) = L - (q/p)·T(L)` is zero at zero, convex, and below zero just after it,
     since `(q/p)·m > 1` for `m > 4` (it is 4, or `m/50 >= 4`). So WHEN the largest silence is
     above its share, `f` has one root above zero, and the loop finds it from above, each cut
     lowering `L`.
   - Why no divisor can be zero or negative: at the root, the `c*` silences cut each take exactly
     `q/p` of the total and the others take the rest, which is above zero, so `c*·q/p < 1`, that is
     `p - q·c* > 0`. The loop meets `c*` before its condition fails. Also `c* < p/q <= m/4`, so the
     index `m-c-1` is never below zero.
   - At the borders: `m = 4` has no cap; `m = 5` caps at 4/5; `m = 199` at 4/199; `m = 200` and
     `m = 201` at 1/50. A prototype checked the loop against a bisection on 30,000 random histories,
     half of them with `m` among 1 to 7, 22, 39, 79, 100 and 198 to 202, and a tenth with silences of
     1.8e19 seconds: the same cut or no cut every time, levels within 6e-14 of each other, no share
     above its limit, and the five borders exact.
   - Why `pre` is summed from the smallest and not taken as `G` minus the largest: one hostile
     time can make a silence of 1.8e19 seconds, next to which the others are below the precision
     of a sum that contains it, and `G - top` then gives a wrong level. A prototype that did the
     subtraction gave levels off by up to 18% on random histories with a silence of 1e16 seconds,
     and sometimes found no level.
5. The weights. `cut[i] = min(gap[i], L)` for a silence, 0 otherwise. `S` is their sum, and the tail is `S / m`, the mean silence: the last commit gets the
   same screen time as a typical one. Without it the last commit would be applied only on the last
   frame (its start would be the end of the replay), and so would every commit that has the
   same time as the last.
6. `starts[0] = 0`, `starts[i] = starts[i-1] + cut[i-1]`, scaled so that the total, `S + tail`,
   is `n`. The scale puts the starts in the same units as `Schedule`'s, where the epsilon of 1e-9
   is meaningful, whatever the size of the times.
7. `place(starts, n, frames)`, the loop of `Schedule`: for frame `f`, `t = n·f/frames`, apply every
   commit whose start is at most `t`, at least one, and all of them at the last frame.

The invariants of `Schedule` hold because `place` is the same code: the starts do not decrease
(cut gaps are not negative), the first start is 0, and the last frame is forced to `n`. No step
divides by a value that can be zero (`m > 0`, `S > 0`, `p - q·c > 0`), and no step can give NaN or
infinity, since the sum of up to 10^6 gaps of at most 1.9e19 stays far below the largest float.

Cases:

| Case | Result |
|---|---|
| 0 commits | nil |
| 1 commit, or all at one time, or time never forward | the `commits` schedule |
| 2 commits, times apart | one silence, no cap, a tail equal to it: each commit takes half, as with `commits` |
| 1 to 4 silences | no cap: the dates as they are |
| 5 to 199 silences | no silence over `4/m` of the silences |
| 200 silences or more | no silence over 2% |
| one far outlier (a wrong time) | one cut silence, and a negative gap after it counted as zero |
| commit times that go back | the gap is zero, the order is kept |

On small histories, measured (longest silence on screen, and share of the silences cut to the
level):

| Silences | Length | Longest silence | Cut |
|---|---|---|---|
| 22 | 11 s | 1.9 s | 14% |
| 39 | 10 s | 1.0 s | 15% |
| 79 | 12 s | 0.6 s | 11% |
| 396 | 27 s | 0.5 s | 4%, as with the plain 2% |

The longest silence is the share times the length, less the tail: 4/22 of 11 s, divided by
1 + 1/22, is 1.9 s.

A negative gap costs at most the time that was going back: with times 100, 90, 120 the gaps are 0
and 30, the real elapsed time being 20. The alternative, comparing with the largest time seen so
far, was left out on purpose: one commit with a time in the far future would turn every later gap
into zero until the real time catches up, which is a whole history in one frame. Counting each gap
from the previous commit alone makes a wrong time cost one gap.

The cost is one pass, one sort of the silences (`slices.Sort`), and the loop: for 66,000
commits, a few milliseconds, once for each build of a scene, as `Schedule` is today.

### Why the committer time

`git log` lists commits by committer time unless told otherwise, and the replay order is that of
`git log --reverse`, so the committer time is the one that is nearly monotone: at most 0.25% of the
commits of any history measured go back. The author date is the one on screen and the one that a
rebase, a cherry-pick or an import leaves far behind: 14% of the commits of rfcs and 8.6% of node
differ from their committer time by more than 30 days. Following the author date would send the
pace back and forth; following the committer time makes the calendar on screen jump sometimes
while the pace stays smooth. The first is the worse picture.

## Automatic duration

```go
const (
    autoCoef, autoWeeksExp, autoCommitsExp = 5.2, 0.25, 0.12
    autoPerCommit                          = 0.5   // most seconds for each commit
    autoMin, autoMax                       = 10, 120
)

func AutoSeconds(commits []history.Commit) float64 {
    n := len(commits)
    w := activeWeeks(commits)                       // 1 <= w <= n
    s := float64(autoCoef * math.Pow(w, autoWeeksExp) * math.Pow(n, autoCommitsExp))
    s = min(s, autoPerCommit*float64(n))
    s = min(max(s, autoMin), autoMax)
    return math.Round(s)
}
```

- `activeWeeks` counts the distinct values of `floorDiv(CTime, 604800)`. `floorDiv` rounds down,
  so negative times fall in the right week and the week of 0 has no double; it cannot overflow.
  Weeks begin on a Thursday, since the epoch does; only the count matters. A `map[int64]struct{}`
  is enough, also for a history of 10^6 commits.
- Every `float64(...)` is explicit, so that the compiler is not allowed to fuse a multiplication
  and an addition (Go may do it on arm64 and some other platforms). The test pins the values of the
  table on the build platforms of the release, and a case near a `.5` is the only place a last-bit
  difference could show, which is why the result is rounded after the clamps.
- `n >= 1` always: a history with no commits is refused before this (`history.ErrNoCommits`).
- The cap per commit only matters for 21 to about 40 commits; below that the minimum wins.

### Measurements

Commits, years, active weeks, still frames and busiest frame are measurements, with the time
schedule at 720 frames and 12 fps (60 s). The length and the pick of the rule are computed from them.
Share is the busiest frame as a share of all the commits.

| History | Commits | Years | Active weeks | Length | Still | Busiest frame | Share | Rule picks |
|---|---|---|---|---|---|---|---|---|
| bitcoin 2009-2012 | 3,468 | 3.3 | 156 | 49 s | 28% | 42 | 1.2% | time |
| cpython 1990-2000 | 15,681 | 10.4 | 493 | 78 s | 13% | 180 | 1.1% | time |
| free-programming-books 2013-2014 | 2,800 | 1.2 | 64 | 38 s | 33% | 73 | 2.6% | time |
| freecodecamp 2018-2019 | 9,850 | 1.5 | 79 | 47 s | 15% | 241 | 2.4% | time |
| git 2005-2006 | 7,631 | 1.7 | 91 | 47 s | 8% | 91 | 1.2% | time |
| kubernetes 2014-2015 | 22,669 | 1.6 | 83 | 52 s | 3% | 118 | 0.5% | time |
| node 2015-2018 | 14,669 | 4.0 | 209 | 63 s | 0% | 142 | 1.0% | time |
| postgres 1996-2005 | 21,738 | 9.5 | 495 | 81 s | 0% | 124 | 0.6% | time |
| progit2 | 2,912 | 12.4 | 405 | 61 s | 37% | 86 | 3.0% | time |
| rfcs 2014-2016 | 2,508 | 2.8 | 146 | 46 s | 30% | 32 | 1.3% | time |
| sqlite | 33,535 | 26.5 | 1,343 | 110 s | 1% | 249 | 0.7% | time |
| terraform 2016-2017 | 8,865 | 1.0 | 55 | 42 s | 13% | 105 | 1.2% | time |
| postgres, whole, first parent | 66,356 | 30.4 | 1,589 | 120 s (124 before the clamp) | 0% | 253 | 0.4% | time |
| peps, whole, first parent | 11,024 | 26.4 | 1,246 | 94 s | 31% | 111 | 1.0% | time |
| 23 commits in 18 days | 23 | 0.05 | 4 | 11 s | 83% (see below) | | | commits |

Every length of the table is the formula applied to its commits and weeks. The synthetic cases,
with the weeks they imply: 3 months and 300 commits, 20 s; 6000 commits, 28 s; 2 months and 60
commits, 14 s; 20 years and 200 commits, 33 s.

The rows above the last were measured with the plain 2% cap. Each has at least 2,508 commits, so
unless most of them share a committer time to the second it has far more than 200 silences, the cap
of R2.3 is the same 2% and the row does not change. The number of silences of each row is not in
the measurements: task 2 measures it again on the histories at hand. The 23-commit history has 22
silences, so its cap is now 4/22: its still share, 97% at 720 frames with the old rule, is 83% at
its resolved length (11 s, 132 frames). The 0.5 s per commit never acts on any row; it acts on
small histories only (30 commits in 30 weeks: 15 s instead of 18).

Why the length of a history of decades stays under two minutes: `W^0.25` doubles between 100 and
1,600 active weeks and `N^0.12` grows by 1.45 between 3,000 and 66,000 commits; the clamp at 120
acts on the largest history only.

## Automatic pace

```go
const (
    autoPaceFPS  = 12    // frames for each second of the replay, whatever --fps says
    autoStillMax = 0.50  // the most still frames, as a share of all
    autoBurstMax = 0.05  // the most commits in one frame, as a share of all
)

func AutoPace(commits []history.Commit, seconds float64) Pace
```

`AutoPace` builds `ScheduleTime(commits, round(seconds × autoPaceFPS))`, counts the still frames
(frame `f > 1` whose count equals that of `f-1`) and the commits applied in the busiest frame
(the first frame counts the commits it applies), and returns `time` WHEN both shares are within
their limits, otherwise `commits`.

What it says in words. `time` is worth having when the dates do not leave the picture still for a
large part of the replay, and do not push most of the history into one moment. A very small
history is mostly still (the 23-commit history: 83% still frames), and a history that was
imported in one day and grew slowly after is mostly one frame (a synthetic one of 5,000 commits in
a day and 100 commits in the next three years: 98% of the commits in one frame, 82% still frames).
In both `commits` is the better picture.

Checks at the resolved length. The rule was measured on 26 histories, those of the table and
others, at their resolved length and 12 frames a second. It picks `time` for 24 and `commits` for
two: the 23-commit history (83% still) and the whole of rfcs, first parent (1,792 commits, 461
active weeks, 59 s: 33% still, busiest frame 9.4% of the commits). Among the histories that get
`time` the highest still share is 42% (the whole of progit2, first parent, 1,026 commits) and the
highest busiest share 3.4% (free-programming-books 2013-2014). So on these 26 histories any
`autoStillMax` from 42% to below 83%, with any `autoBurstMax` from 3.4% to below 9.4%, gives the
same choices: the whole of rfcs is left out by its busiest frame alone, the small history by its
still share. 50% and 5% are inside those ranges. Synthetic histories, at the resolved length and
12 frames a second, with the cap of R2.3:

| History | Still | Busiest share | Picks |
|---|---|---|---|
| 5,000 commits in a day, then 100 over three years | 82% | 98% | commits |
| 2,000 commits, steady over five years | 0% | 0.2% | time |
| 200 commits, random over 20 years | 63% | 2.0% | commits |
| 30 bursts of 100 commits, a day each, over two years | 51% | 0.6% | commits |
| 300 commits over a year, one with a time in the year 33,000 | 39% | 1.3% | time |

The bursts case sits on the limit of the still share; the maintainer may judge it by eye at the
review point. The choice does not depend on `--fps`, on the terminal or on the platform, and uses
only the committer times and the number of commits.

## Resolving

```go
type Pace string
const (PaceCommits Pace = "commits"; PaceTime Pace = "time"; PaceAuto Pace = "auto")

type Pacing struct {
    Pace         Pace    // "" is the default of DefaultPacing
    Duration     float64 // seconds, used when AutoDuration is false; 0 and not AutoDuration is the default
    AutoDuration bool
}
type Timing struct { Frames int; Pace Pace } // Pace is commits or time; "" is commits
type Resolved struct {
    Timing
    Seconds                 float64
    AutoDuration, AutoPace  bool
}

func (p Pacing) Resolve(h *history.History, fps int) Resolved
func (t Timing) Schedule(commits []history.Commit) []int
```

`Resolve`: seconds from `AutoSeconds` or the number; the pace from `AutoPace` or the value;
`Frames = FrameCount(seconds, fps)`. It does not fail: a bad flag value is refused earlier, by
`ParsePace` and `ParseDuration`, which return `(value, error)` and are the only parsers, for the
command line and for the web API alike. `DefaultPacing` is the one `Pacing` value that holds the
defaults: until task 5 it is 60 s and `commits`, from task 5 `auto` and `auto` (R1.1, R3.6).

## The command line

- `--pace` is a `string` flag, parsed after the flags by `ParsePace`.
- `--duration` becomes a flag of a type of its own (`flag.Value`) that holds a number or `auto`.
  Its `Set` returns an error for a text that is neither, so the `flag` package prints
  `invalid value "abc" for flag -duration: …` and exits with 2, as the numeric flag does today.
  The check that a number is positive and finite stays where it is, with its message
  (`repolapse: --duration must be positive`), so the existing tests keep their text.
  `-h` shows the default as text.
- `runPlain`, `runPlay` and `runSnapshot` call `Resolve` after the history is open, the filter
  line, and `look.Check`, and use `Resolved.Frames` where `FrameCount` is called. `snapshot`'s
  message `--frame must be between 1 and N` then gives the resolved N.
- The line of R6.1 is written by one function, `reportPacing(stderr, r Resolved)`, called next to
  `reportFilter`, only when `r.AutoDuration || r.AutoPace` and `isTerminal(stderr)`. For the
  replay it comes before the screen is taken over, so it stays in the scrollback. Format:
  `replay: 49 s (auto), pace by time (auto)`, or with `(auto)` on one part only.
- `export` and `stats` do not get the flags, and nothing else in the terminal says what `auto`
  chose (R6.3).

## Web

### Loading

- `internal/webapi.Options` gets `Pace string`, `AutoDuration bool` and `HasStart bool` (the link
  has a `t`); with `Duration` they make a `Pacing`. The zero `Options` is the default of the
  program, so the page can leave them out and the defaults are held only in Go. `MaxDuration` (600)
  and the 0.1 lower limit apply to a number, as they do. `Load(data, duration, fps)` stays and keeps
  its meaning.
- The rule for old links (R7.3) is in `LoadWith`, with two named constants of `webapi` side by
  side, `LinkStartDuration` = 60 seconds and `LinkStartPace` = `commits`, with a comment that says
  they are the defaults of the links written before `auto`. They are not the defaults of the
  program and do not change with it. WHEN `HasStart` is true and `Duration` is 0 and
  `AutoDuration` is false, the length is `LinkStartDuration`. WHEN `HasStart` is true and `Pace` is
  empty, the pace is `LinkStartPace`. The two tests are independent: a link with `t` and a
  `duration` but no `pace` plays with `commits`, and a link with `t` and a `pace` but no `duration`
  plays for 60 seconds. A value in the link always wins.
- `Info` gets `Seconds float64`, `Pace string`, `AutoDuration bool` and `AutoPace bool`.
  `Frames` and `Steps` stay. There is no `DefaultPace`: the page writes `pace` into the address
  whenever the visitor chooses one, so it never has to compare with the default.
- `LoadWith` applies the filter, then `Resolve`, then builds the replay with the `Timing`.
- `web/logic.js` `parseParams`: `duration` is a number, the string `auto`, or `null` when absent or
  invalid, and `pace` is `commits`, `time`, `auto` or `null`; an unknown `pace` adds a message to
  `warnings`. A bad `duration` is dropped without a message, as today. `hasStart` is true when the
  link has a `t` parameter. `DEFAULT_DURATION` is removed, since the default is held in Go. `t`
  itself is unchanged: seconds from the start, clamped to the end.
- `cmd/repolapse-web` `load` reads `duration` as a number or the string `auto`, `pace` as a string
  and `hasStart` as a boolean, and returns the new fields of `Info`.

### Changing them without reading the file again

The filter and the path of the file are applied at load, and the file is decoded once. Pace and
length are a property of the schedule, which is built from the history that `Player` already keeps
(`p.h`), in the same rebuild that `Configure` does for a new look. So:

- `Player.SetPacing(pace string, duration float64, auto bool) (Info, error)` resolves again on
  `p.h` and calls `Replay.SetTiming`. It refuses the values that `LoadWith` refuses. The cost is one
  scene rebuild, as for a change of style. `cmd/repolapse-web` exposes it as
  `setPacing({pace, duration})`, with `duration` a number or `auto`, returning
  `{steps, frames, seconds, pace, autoDuration, autoPace}` or `{error}`.
- The page keeps the place as a share of the frames of the replay: a step `s` within the frames goes
  to `max(1, round(s / frames × newFrames))`; a step in the held picture goes to the same place in
  the new held picture. It then seeks the clock to the start of that step.

### The panel

- The options panel gets a section "Pace and length" above the style: three choices for the pace
  (`By commit`, `By date`, `Automatic`) and a list for the length (`Automatic`, 15, 30, 60, 120 and
  300 seconds, and the number of the link when it is another one). A choice is applied at once
  through `setPacing`. The list of lengths is a starting point for the review point of task 7.
- Under them, one line of text: what is on show, for example `49 s, by date (both chosen
  automatically)`. It is set with `textContent`.
- The address: `pace` is written as soon as the visitor chooses a pace in the panel, also when
  the choice is the default, and `duration` likewise for a length: a `t` left in the address then
  cannot be read as 60 seconds or as `commits` (R7.5). Before any choice, a `pace` or a `duration`
  of the link stays as it was. `t` is not touched.
- The message to a host page, `repolapse-options`, gets `pace` and `duration`, with an empty value
  for one that is not in the address.

### What the visitor is told

- The time in the bar (`#time`) gets a `title`, the tooltip, and an `aria-describedby` that points
  to a hidden element with the same text, for screen readers: `Length 49 seconds, chosen
  automatically. Pace by date, chosen automatically.` The text says `chosen automatically` only for
  a part that came from `auto`. It is set with `textContent` and changes with every `setPacing`.
- The notice box is not used for it (R6.4). It keeps the messages of parameters that were left
  out, among them an unknown `pace`.
- The total shown in the bar is `startOf(steps)`, which includes the held picture: a 49 s replay
  reads `0:52`. That is as today for a number of seconds and is not changed by this work.

## What the defaults touch

From task 5 the default length and the default pace are `auto`. The changes:

- Constants: `defaultDuration` in `cmd/repolapse/main.go` (60.0), `DefaultDuration` in
  `internal/webapi/webapi.go` (60.0) and `DEFAULT_DURATION` in `web/logic.js` (removed by this
  design) give way to `replay.DefaultPacing`.
- Tests that expect 60 s: `internal/webapi/webapi_test.go` `TestDefaults` (1440 frames, 24 fps);
  `web/test/logic.test.mjs`, the defaults on line 9 and the `duration` lines 22 and 23.
- Tests that give no `--duration` and do not depend on the frame count:
  `cmd/repolapse/export_test.go` (`snapshot --frame 30`) and `cmd/repolapse/filter_test.go`
  (`--plain`, `snapshot --frame 1`, `snapshot --at`). With `auto` they get at least 10 s, 240
  frames at 24 fps, so frames 1 and 30 stay in range; they are run again, not changed. Every other
  test of `cmd/repolapse` and every page of `web/test/e2e.mjs` gives a length.
- `cmd/repolapse/integration_test.go`: its Go-history test, skipped without a clone, expects 720
  frames ("60 seconds at 12 fps") while the default today gives 1,440 at 24 fps. It is out of date
  already, and with `auto` the count is that of the Go history's resolved length.
- Docs: the table of defaults in `README.md` (line 113) and in `docs/web-player.md`; section 3 of
  `docs/algorithms.md`; the help text of `--duration`.
- `--plain` scripts: the frame count follows the history. `snapshot --frame N` with a fixed N shows
  another moment, or is refused when N is over the new range; `--at` and `--summary` are not
  affected.
- Links: a link with `t` and no `duration` keeps 60 s, and a link with `t` and no `pace` keeps
  `commits`, each on its own; a link with no `t` plays at the resolved length and pace; `duration`
  and `pace` in a link always win.
- Scripts and workflows that run repolapse with no length and no pace and rely on 60 seconds and
  the `commits` schedule (the `REPOLAPSE_CHECK_PLAIN` check, the integration test) name them.

The tests that rely on the `commits` schedule or on 60 seconds without naming them must name them,
or be shown to give the same result, for example
`TestSnapshotAt` in `cmd/repolapse/snapshot_test.go`, whose comment explains the frames with the
`commits` schedule. The goldens of `internal/plain` and the tests of `internal/histfile` call
`Schedule` with a number of frames and do not change. The round trip tests (a filtered export and
the directory) use the same pace on both sides. An assertion is never weakened to make it pass.

## Errors and exit codes

| Case | Message | Status |
|---|---|---|
| Unknown `--pace` | `repolapse: unknown pace "X": use commits, time or auto` | 2 |
| `--duration` neither a number nor `auto` | `invalid value "X" for flag -duration: …` (from `flag`) | 2 |
| `--duration` zero, negative, NaN or infinite | `repolapse: --duration must be positive` | 2 |
| `--pace` or `--duration` on `export` or `stats` | unknown flag, as today | 2 |
| `--frame` over the resolved frames | `--frame must be between 1 and N` | 2 |
| `auto` on any history that loads | no error | |
| Web: unknown `pace` in the link | a line in the notice box, the default pace is used | |
| Web: `duration` out of range or not a number | the default is used, as today, or 60 s with `t` | |
| Web: `setPacing` with a value `LoadWith` refuses | `{error}`, the replay is unchanged | |

## Testing

- `internal/scene/skyline`: a frozen table of `Schedule` outputs (task 1); `ScheduleTime` on random
  histories (the invariants and, against a slow reference that finds the level by bisection, the
  level and the counts, hostile times included); the fallback with no silence; no cap with 1 to 4
  silences; the tail (two commits take half each); the cap at the borders `m` = 4, 5, 199, 200 and
  201, and the measured cases of 22, 39, 79 and 396 silences;
  hostile times (`MinInt64` next to `MaxInt64`, all equal, all negative, descending, alternating
  huge and zero, one outlier at each end); a fuzz test that builds times from bytes and checks the
  invariants.
- `internal/replay`: `AutoSeconds` on the table of this design, on the clamps, on weeks around the
  epoch and with negative times; `AutoPace` on the table, on each side of each threshold, and on the
  synthetic histories; `Resolve` with each combination; `Replay.SetTiming`.
- `cmd/repolapse`: the flags, the messages and statuses of the table, the line of R6.1 (it needs a
  terminal for the error output, so the function is tested directly and the flags with a buffer, which
  prints nothing), `--plain` with `--pace commits` equal to the output without a pace flag
  (while that is the default), `--plain` with each pace over a history file and an anonymised one,
  `snapshot` with each pace, `--at`, `--summary`.
- `internal/webapi`: `Options` with each pace and `auto`, the limits, the same length as the command
  line for the same history, `HasStart` with and without a `Duration` (60 s only without one),
  `SetPacing` without decoding again (the decode count is checked with a reader that counts), and
  `SetPacing` refusing what `LoadWith` refuses.
- `web/test/logic.test.mjs`: the parameters, `auto`, the unknown `pace`, the absence of both,
  `hasStart`. `web/test/e2e.mjs`: a link with `t` and no `duration` plays for 60 s and starts at
  the same step as before this work; a link with `t` and no `pace` plays with `commits`; a link with
  `duration` or `pace` and `t` uses them; a length or a pace chosen in the panel writes `duration`
  or `pace` into the address, also when it is the default; the tooltip and the panel line.
- No change with `--pace commits`: every existing test passes untouched, apart from what "What the
  defaults touch" names.
