# Requirements: building plan, city simulation and `--plain` output

Scope: the logic of the skyline scene, with no drawing. It turns a `history.History` into a fixed
building plan, advances a city frame by frame, and prints the result in the plain text format.

Reference behaviour: the Python program in
[repolapse-lab](https://github.com/ctaverna/repolapse-lab/tree/2026-12-ergo-open-weight/benchmarks/2026-12-ergo-open-weight/results/opus-r2),
file `skyline.py`. The plain format is checked by `harness/check_plain.py` in the same folder.

Glossary: *building* = a group of paths shown as one tower. *Scale* = files per floor.
*Frame* = one step of the replay. *Schedule* = for each frame, how many commits are applied.

## R1. Building plan

**User story:** as a viewer, I want a stable set of buildings, so that buildings do not jump
around as files come and go.

1. The plan SHALL partition every path that appears in the replay (initial files and all changes)
   into exactly one building.
2. The plan SHALL weigh each directory by its peak file count, sampled every `max(1, n/400)`
   commits, so a directory that exists only briefly does not get its own building.
3. The plan SHALL search for a threshold that gives about 20 buildings, and SHALL accept 12 to 30.
4. WHEN a directory is above the threshold and has child directories, the plan SHALL split it into
   its children, plus a `dir/*` building for its direct files when it has any.
5. Small sibling directories SHALL be grouped, per parent, into buildings of at most the
   threshold; what is left over from every parent SHALL be grouped again across parents (a
   `misc` building). A `suburbs` building SHALL exist only for a remainder that has nothing to
   join, and SHALL be lighter than every other building.
6. Buildings SHALL be ordered by district, then by name, with `suburbs` last.
7. The plan SHALL be deterministic: wherever Python depends on set order, the Go code SHALL use an
   explicit sort.
8. A building that groups sibling directories SHALL be named after its largest current member,
   changing name only when another member exceeds the current one by 25% plus 2 files.

## R2. City state

**User story:** as a viewer, I want every commit applied exactly once, so that the numbers are true.

1. `Update(frame)` SHALL apply all commits up to the schedule value for that frame, in order, and
   SHALL always advance the state, whether or not the frame is drawn later.
2. The file count of each building SHALL equal the number of live files that belong to it.
3. The sum of the file counts of all buildings after the last frame SHALL equal the number of
   files of the last replayed commit (`git ls-tree`).
4. The count of commits per author SHALL equal `git shortlog -sn` for the same window.
5. A building SHALL go through the states empty, build, up, demo, empty, driven by its file count.

## R3. Pacing

1. The schedule SHALL have exactly `round(duration × fps)` frames, at least 1.
2. The schedule SHALL be non-decreasing, SHALL end at the total number of commits, and SHALL apply
   at least one commit at the first frame.
3. Gaps between commits longer than 7 days SHALL add a bonus of `log10(days) × max(1, n/250)`
   weight, and the total bonus SHALL NOT exceed 25% of `n`.

## R4. Camera and scale

1. The scale SHALL be kept in hundredths of files per floor. Below 4 it SHALL move in steps of a
   quarter, from 4 up in whole numbers.
2. The scale SHALL NEVER decrease.
3. The scale SHALL NOT grow by more than 25% from one frame to the next.
4. WHEN the tallest building would not fit, the target scale SHALL rise to the next value of the
   "nice" list that leaves a margin of 20%.
5. A pull-back SHALL span more than one frame: the scale SHALL never close the whole gap to the
   target in one frame.
6. WHEN the spike that caused a pull-back has gone, the target SHALL settle on the next round value.
7. The floors of a building SHALL be `ceil(files / scale)`, computed with integers.
8. WHEN the replay starts in the middle of a history, the initial scale SHALL frame the existing
   city.
9. The camera SHALL NOT announce itself with text. The zoom SHALL be perceived through motion: the
   city SHALL expose the facts a renderer needs (whether a pull-back is in progress, the scale it
   started from, its progress on a logarithmic scale) and nothing about wording.

## R5. Plain output

**User story:** as a developer, I want a text format that a program can check.

1. `--plain` SHALL print, for each frame, in this order: the line
   `FRAME <n> COMMIT <i>/<total> <YYYY-MM-DD> <short-hash>`, the line `SCALE <value>`, one
   `BUILDING <name>\t<files>\t<floors>` line per standing building, up to 10 `AUTHOR <name>\t<count>`
   lines sorted by count descending then name, and an empty line.
2. After the last frame it SHALL print `SUMMARY`, every author sorted the same way, and
   `TOTAL files=<n> commits=<n>`.
3. The output SHALL NOT contain escape sequences.
4. The plain geometry SHALL be 120×40.
5. The output SHALL pass every hard check of `check_plain.py` on the Go repository, 1972 to
   2012-03-29 (12,795 commits, 261 authors, 3,340 files).

## R6. Architecture constraints

1. `Scene.Update` SHALL mutate state; `Scene.Render` SHALL be pure (Render is out of scope here
   but the interface SHALL be defined now).
2. Randomness, where needed later, SHALL use a seeded generator owned by the scene.
3. Packages SHALL be `internal/plan`, `internal/scene` and `internal/scene/skyline`,
   `internal/plain`. `internal/history` SHALL NOT import them.
4. No new third-party dependency SHALL be added for this scope.

## Out of scope

Drawing, colours, terminal playback, GIF export, URL input.
