# Requirements: drawing the skyline

Scope: turn the city (`internal/scene/skyline`, already built) into a grid of coloured character
cells, encode that grid as terminal output, and add a `snapshot` command to look at one frame.

Out of scope: the player (alternate screen, raw mode, timing, resize, signals, end summary
pause), GIF export, URL input. Those come in later specs and consume what this one builds.

Reference look: the program in
[repolapse-lab](https://github.com/ctaverna/repolapse-lab/tree/2026-12-ergo-open-weight/benchmarks/2026-12-ergo-open-weight/results/opus-r2),
file `skyline.py`. It is a starting point for the look, not a contract: the look may improve.
What is a contract is below.

Glossary: *cell* = one character position with a rune, a foreground and a background colour.
*Grid* = the cells of one frame. *Render* = turning the city state into a grid. *Cue* = something
on screen that tells the viewer the camera is moving.

## R1. Cell grid

1. A `Grid` SHALL hold, for each cell, a rune, a foreground RGB colour and a background RGB colour.
2. Writing outside the grid SHALL be ignored, never panic.
3. Writing text SHALL respect the display width of each rune: wide runes take two cells, combining
   runes take none, and a wide rune that does not fit SHALL NOT be half drawn.
4. A grid SHALL support a clipping row: rows above it are not drawn, so a tower taller than the
   view is cut at the header.

## R2. Render is pure and deterministic

**User story:** as a developer, I want any frame to be the same whether or not earlier frames were
drawn, so that skipping frames and exporting are safe.

1. `Render` SHALL NOT change any state of the city.
2. All animation state SHALL be advanced by `Update`: animated heights, horizontal positions,
   lit windows, the sky clock, the commit shown in the ticker, and cranes.
3. `Render` SHALL be a function of the city state, the frame number and the layout only. It SHALL
   NOT read the wall clock or a global random generator.
4. Randomness (stars, cars, rubble) SHALL come from a generator seeded from fixed values.
5. Rendering the same state twice SHALL give identical grids.
6. A city updated through frames 1..n SHALL render the same frame n whether or not `Render` was
   called on the frames before it.

## R3. Sky

**User story:** as a viewer, I want the sky to follow the time of day without flicker.

1. The sky SHALL follow the local time of day of the commits being shown, with sunrise and sunset
   that vary with the season.
2. The luminance of the sky's zenith and horizon colours SHALL change by at most 8 (on a 0 to 255
   scale) from one frame to the next.
3. Within any window of 12 frames, the direction of the sky's luminance change SHALL flip at most
   twice.
4. The sky clock SHALL run only forward while the replay plays: a commit that is a little behind
   the clock is waited for, not run back to, because running back and forth makes a sky flicker.
   After the replay has ended it MAY settle backward onto the last commit.
5. Stars, a sun and a moon SHALL be drawn according to the time of day. Stars SHALL twinkle as a
   function of the frame number.
6. The sky and its smoothing SHALL be advanced in `Update`, and SHALL satisfy R3.2 and R3.3 on the
   history of Go from 1972 to 2012 at 12 fps over 60 seconds.

## R4. Buildings

1. Each standing building SHALL be drawn as a tower of floors with a body colour from its
   district, windows, and a roof.
2. Variety SHALL come from a stable hash of the building's name: at least six roof shapes, four
   window patterns, and a small variation of width and tone. A building SHALL look the same in
   every frame and every run.
3. The height of a tower SHALL be drawn from `files / scale` at sub-row resolution (partial block
   characters), not from whole floors, so that a change of scale is not a jump of whole rows.
4. A tower taller than the view SHALL be cut by the clipping row.
   A roof SHALL be a solid silhouette joined to the tower: the row above the whole floors is a
   slab that shows the rest of the partial top row, so there is never sky between a tower and its
   roof, and no piece of a roof floats above another.
5. A building under construction SHALL show scaffolding. At most one crane SHALL be shown per 40
   columns of width.
6. A building being demolished SHALL show rubble and dust that settle over the demolition time.
7. When a commit touches a file, a window of the building SHALL light in the colour of its author
   and fade over about 1.6 seconds: new files flash brighter, deleted files flash red, then dark.
8. At night, a share of windows SHALL be lit in a warm colour, steadily, not flickering from
   frame to frame.
9. Buildings SHALL be laid out left to right in plan order, centred, and SHALL move smoothly to
   their new places when a building appears or disappears.

## R5. The camera is seen, not announced

**User story:** as a viewer, I want to feel the camera pull back, with no text telling me so.

1. The frame SHALL NOT contain a caption, label or legend whose job is to announce the zoom.
2. While the scale grows, all towers SHALL shrink by the same factor, about their base, in the
   same frame.
3. The frame SHALL include a cue that is fixed to the world rather than to the buildings, so the
   eye reads the change as camera movement. The cue SHALL fade in with the pull-back and fade out
   once the camera has arrived. It has two parts that share the same lines: a grid of faint dashed
   horizontal lines across the sky at round numbers of files (1, 2, 5, 10, ...), which sink toward
   the street as the scale grows, and a ruler of short ticks beside the first tower at the same
   heights, with the number of files when there is room for it. Lines of a finer level SHALL
   cross-fade into the next coarser level as they get closer than three rows.
4. The cue SHALL NOT use more than 15% of the cells of the frame, and SHALL NOT hide towers.
5. A test SHALL check that no frame of a pull-back contains the words "camera", "pulling" or "zoom", nor the scale as text, and that the cue itself writes only digits.
6. A test SHALL check that, during a pull-back, the drawn height of every unchanged building
   never grows from one frame to the next.

## R6. Header, billboard, ticker, summary

1. The header SHALL show the repository name, the commit count so far and the total, and the date
   of the commit shown, large when the screen is at least 98×30 and small otherwise, with the
   weekday, time and offset of that commit.
2. The header SHALL show the number of files and standing buildings. It SHALL NOT show the scale
   as text.
3. Building news ("going up", "coming down") SHALL appear for about 2.5 seconds.
4. A billboard SHALL list the ten busiest authors, most first, each with a stable colour (the
   busiest get the most distinct colours); the author of the commit shown SHALL be highlighted
   even when not in the top ten.
5. The ticker SHALL show the short hash, author and subject of the commit shown, fitted to the
   width.
6. The last frame SHALL be able to draw a summary panel: period, commits and authors, files and
   buildings, top builders.
7. Every text SHALL be fitted to its space with an ellipsis, by display width.

## R7. Layout

1. The layout SHALL adapt from 80×24 to 200×60 without overlaps between header, billboard, city,
   street labels and ticker.
2. Below 40×14 the frame SHALL be a single line saying the terminal is too small.
3. `Render` SHALL NOT panic for any grid size from 1×1 up.
4. Building names SHALL sit under their towers, each centred on its tower, shortened to fit, and
   SHALL NOT overlap. Buildings that share a district SHALL be joined by a bracket with the
   district name when there is room.
5. When the layout changes, the city SHALL be re-laid-out by `Update` from the new size.

## R8. Terminal encoding

1. A grid SHALL be encoded as a string of ANSI escape sequences that draws it from the top-left
   corner, with one colour change per run of equal colours.
2. Colour modes SHALL be: true colour, 256 colours, 16 colours, and none. `NO_COLOR` SHALL select
   none, in which case the frame is drawn with runes only.
3. The colour reduction SHALL be deterministic and tested against known values.
4. The encoder SHALL NOT write a line break after the last row.
5. No new third-party dependency SHALL be added except a rune-width library.

## R9. The `snapshot` command

**User story:** as a developer, I want to see one frame without playing the whole replay.

1. `repolapse snapshot [--since D] [--until D] [--duration S] [--fps N] [--size WxH]
   [--color MODE] (--frame N | --at DATE) REPO` SHALL print one frame to standard output.
2. `--at DATE` SHALL pick the first frame whose commit date is on or after DATE.
3. The frame SHALL be produced by running `Update` from frame 1 up to the chosen one, so it equals
   the frame the player would show.
4. `--color` SHALL default to the best mode the terminal supports, or none when the output is not
   a terminal.
5. Errors SHALL follow the exit codes of the main command.

## R10. Performance and tests

1. Updating, rendering and encoding one frame at 120×40 SHALL take under 20 ms on a laptop
   (so 12 fps leaves room), and a benchmark SHALL record it. There is no hard limit in CI.
2. Tests SHALL cover: grid clipping and width; encoder runs and colour modes; purity and
   determinism (R2); sky limits (R3); zoom properties (R5); a matrix of sizes without panic
   (R7); golden frames of two small repositories, as text plus a hash of the colours.
3. A test on the Go history (gated by `REPOLAPSE_TEST_GO_REPO`) SHALL check R3.2, R3.3 and R5.6
   over 720 frames.
