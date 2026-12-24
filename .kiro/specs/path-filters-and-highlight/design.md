# Design: path filters and author highlight

## Data flow

```
 args ──► filterFlags ──► pathfilter.Compile ──► source.Options.Filter
                                                        │
 directory / URL / history file ──► source.Open ────────┤
                                                        ▼
                                          history.Filter(h, f)  (pure)
                                                        │
                       ┌────────────────────────────────┼───────────────┐
                       ▼                                ▼               ▼
                 histfile.Anonymize ──► Encode     plan.Build      stats / counts
                    (export)                       Schedule
                                                   colours
                                                        │
 --highlight ──► replay.Look.Highlight ──► SetHighlight on City and Map
```

The filter runs once, at the end of `source.Open`, whatever the input. Everything after it sees
a normal `*history.History`, so the plan, the schedule, the colours, the plain output, `export`
and `stats` need no filter code. The highlight is a look setting and never touches the history.

## Packages

- `internal/pathfilter` (new): `Compile(only, exclude []string) (*Filter, error)`, and
  `(*Filter).Selected(path string) bool`. Holds the matcher. Imports only the standard library.
- `internal/history/filter.go` (new):
  `Filter(h *History, selected func(string) bool) (*History, Stats, error)`. `Stats` holds the counts
  before and after, for the one-line report. The errors are `ErrNoFiles` and `ErrNoSelectedChanges`;
  they are here so that `internal/webapi` can use them without importing `source`.
- `internal/source/source.go`: `Options` gets `Filter *pathfilter.Filter`; `Open` applies it after
  the history is loaded, for a directory, a URL and a file. `ErrNoFiles` is that of `history`.
  `Source.Filtered` holds the `Stats`, nil without a filter.
- `cmd/repolapse`: `filterFlags(fs)` next to `dateFlags`, used by the replay, `export`, `stats`
  and `snapshot`. `lookFlags` gets `--highlight`.
- `internal/replay/look.go`: `Look.Highlight string`, and the check of the name in `Build`.
- `internal/scene/skyline`, `internal/scene/territory`: `SetHighlight(name string)`.
- `internal/webapi`, `cmd/repolapse-web`, `web/logic.js`, `web/player.js`: the three parameters.

## Pattern matching

A pattern is compiled once into a list of segments. A segment is a literal, a `**`, or a glob
that goes to a small matcher of our own, because `path.Match` has no escape that fits R1.2 on
every platform and does not know `**`. The matcher supports `*`, `?`, `[set]`, `[a-z]`,
`[!set]`, `[^set]` and `\x`, inside one segment, byte by byte on UTF-8 runes.

Anchoring (R1.4): a pattern with one segment and no leading `/` is compiled as `**/` + pattern.
A pattern with more than one segment, or a leading `/`, is anchored at the root. A trailing `/` is
taken off first, so it does not count as a segment; it marks the pattern as one for directories.
An escaped `/` is a `/`.

Directory match (R1.5): a pattern `p` is compiled as `p/**`, which matches a path `a/b/c` when `p`
matches any prefix `a`, `a/b` or `a/b/c`. A pattern for directories only is compiled as `p/*/**`, so
there must be something under the directory. `Filter` asks once per distinct path and keeps the
answer in a map.

`**` is matched by a loop with a backtrack index, not by recursion, so a hostile pattern such as
`**/**/**/x` stays linear in the product of the segment counts and cannot blow the stack.
Compile refuses more than 32 segments in a pattern, and an empty segment (`a//b`), which could
never match.

`Selected(path)` is: `(len(only)==0 || any(only)) && !any(exclude)`.

Errors (R1.7): `Compile` returns a `*PatternError` that names the list and the pattern. The command prints it as
`repolapse: --exclude "[": unclosed [` and exits with status 2, like other bad flags.

## Filtering the history

`history.Filter` works change by change, because changes are relative to the previously replayed
commit, so dropping a change never makes a later one wrong, and a file that was never shown never
needs to be removed.

1. `Initial`: keep the selected paths, in the same order.
2. For each commit, keep the selected changes. WHEN none is kept, drop the commit, also when it had
   no changes at the start (R2.4): otherwise the merges would outnumber the rest in a narrow filter.
3. Return a new `History` that shares the strings but not the slices. The input is not changed.
   To honour R5.4 each kept commit gets a slice of exactly the size it needs, the dropped commits
   are not copied, and `source.Open` drops the input at once, so nothing is held twice.
4. WHEN no path was selected, neither in `Initial` nor in a change, return `ErrNoFiles`. The files at
   the end do not decide it: a folder deleted since can be replayed. WHEN paths were selected but no
   commit is left, return `ErrNoSelectedChanges`: the scenes need at least one commit.

The effect on later stages, all of them by construction:

- `plan.Build` measures `Initial` and `Changes`, so the city is laid out on the selected files.
- `skyline.Schedule` works on the kept commits, so the gaps over seven days are computed between
  them.
- `authorColors` ranks the authors by the kept commits (R2.5). Authors with no commit left vanish.
- `histfile.Encode` builds its tables from the given history, so the file holds only what is kept.
- `--since` and `--until` are applied by `git log` before the filter, so the window is the same
  as without a filter (R5.2).

The report line comes from `Stats` and is printed by the command, not by `source`.

## Highlight

`Look.Highlight` is a name. `Look.Build` looks it up among the authors of the history, comparing
`strings.EqualFold` on trimmed names, and returns `ErrUnknownAuthor` when none matches. Names
that differ only by case are different authors to the history, so the lookup gives every author
that matches, as spelled in the history. It then calls `SetHighlight(names ...string)` on the
scene with all of them.

Colours are the point where the grey goes in, so every use is covered at once:

- Skyline: `City.Color(author)` returns `Grey(c)` when a highlight is set and the author is not
  one of the named ones (`City.Dimmed`). It is used by the lit windows, the touch tint, the
  traffic, the board and the ticker (`applyUntil`, `spawnVehicle`, `DrawBoard`, the ticker line).
- Territory: `New` copies `skyline.AuthorColors` into `Map.base` and `Map.colors`. `SetHighlight`
  replaces every entry of `colors` but those of the named authors by `Grey(base)`, and keeps in
  `Map.grey` which authors are in grey. The tiles, the labels and the board read `Map.colors`.

`Grey(c)` is a desaturation to the luma of `c` times `greyFactor` (0.70), and never darker than
`greyMin` (136 of 255). The grey keeps some of the brightness difference between authors, and the
minimum keeps a name drawn in grey readable: `DrawBoard` draws a name at 0.95 of its colour on
`boardPanel`, and the ticker draws it as it is on the ticker background (`tickerBG` in the
skyline, `headerBG` in the map). `TestGreyContrast` computes the WCAG contrast of both for every
palette colour, the colour of an unknown author and the hues past the palette, and requires 4.5.
The two constants are to judge by eye at the review point (task 6).

`colors` are never recomputed, so the colour of a highlighted author is the one they have
without the option (R3.2). The `--plain` frames carry no colour and are unchanged.

Flash (R3.7). Without a rule, a tile that changes goes toward white (`flashChanged` 0.8,
`flashAdded` 1.0), and the skyline window of a new file starts white, whoever the author is: with
a highlight, the tiles of the authors in grey would be the brightest. So while a highlight is on:

- Treemap and petri dish: `tileColor` limits the share toward white of a tile of an author in
  grey to `skyline.GreyFlash` (0.2), added or changed.
- Skyline: a `Window` carries `Grey`, set from `City.Dimmed` when the commit is applied. The
  white of a new file's window is then mixed toward white by `GreyFlash` only. The window of a
  modified file never went to white and is unchanged; the red `x` of a deletion is unchanged.
- The flash of a highlighted author, the red of a deleted tile and every picture without a
  highlight go through the same code as before, with the same numbers.
- The brighter rim of a busy colony (`rimShare`) follows the vitality of the colony, not a file
  change, and is not changed.

With `--color none` no colour is written, so the option has no visible effect. The manual says so.

## Web

- `web/logic.js` `parseParams` reads `exclude`, `only` and `highlight`. A list parser accepts at
  most 20 items of at most 100 characters, splitting on commas, and a text parser accepts at most
  100 characters of text without control characters. Over the limit the value is dropped and
  `parseParams` returns a `warnings` list that the page shows in its message box.
- The message box (`#notice`) is at the top of the page, is announced to screen readers
  (`role="status"`) and has a button to close it. It holds one line per message and is hidden
  when there is none; the replay plays under it.
- `cmd/repolapse-web` `load` passes `exclude`, `only` and `highlight` to `webapi.Options`.
  `webapi.LoadWith` compiles the filter and applies it between `histfile.Decode` and `replay.New`.
  A compile error, `ErrNoFiles` or `ErrNoSelectedChanges` is returned to the page as a message in
  `Info.Notices`, and the player then loads the unfiltered history.
- The highlight goes through `Player.Configure`, next to `style`, `scenery` and `hud`, so it is
  applied without reloading: `Configure(style, scenery, hud, highlight string) (steps int, notice
  string, err error)`. An unknown name is not an error: it leaves the highlight off, the other
  settings are applied, and `notice` carries the message.
- Names and patterns are written to the page with `textContent` only.

## Errors and exit codes

| Case                                              | Message                             | Status |
| ------------------------------------------------- | ----------------------------------- | ------ |
| Bad pattern                                       | names the flag and the pattern      | 2      |
| No file selected                                  | `no file matches the filters`       | 1      |
| Files selected, but no commit changes them        | `no commit changes the files the filters keep` | 1 |
| Unknown author for `--highlight`                  | `no author named "NAME"`            | 1      |
| `--highlight` on `export` or `stats`              | unknown flag, as today              | 2      |

## Testing

- `internal/pathfilter`: table tests for every rule of R1, a fuzz test on `Compile` and
  `Selected` (no panic, no match outside the path, bounded time), and a test that `**/**/**/x`
  on a long path finishes quickly.
- `internal/history`: tests for `Filter` on a synthetic history: folder `--only`, vendored
  `--exclude`, both, a commit that becomes empty, an originally empty commit that is dropped, no
  file selected, no commit left, `Initial` filtered, input not changed.
- `internal/source`: a filter on a directory (the test repository in `internal/testrepo`), on a
  history file, and with `--since`.
- `cmd/repolapse`: the round trip of R5.2: `export` with a filter, then `--plain` of the file,
  equal to `--plain` of the directory with the same filter; the report line; the exit codes.
- Highlight: colours of the named and of the other authors in each scene, two spellings of one
  name, the contrast of the grey, the limited flash, the plain output unchanged, the unknown name,
  the combination with a filter.
- Web: `web/test/logic.test.mjs` for the parameters and limits, `internal/webapi/webapi_test.go`
  for the filter and the highlight through `LoadWith` and `Configure`.
- No filter, no change: the existing golden tests pass untouched (R2.7).
