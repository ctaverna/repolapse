# How the city is computed

This page describes the logic behind the skyline, with no drawing involved: how a Git history
becomes buildings, a pace and a camera, and how `--plain` prints it. The code is in
`internal/history`, `internal/plan`, `internal/scene/skyline` and `internal/plain`.

```
git ──► history.Load ──► plan.Build ──► skyline.City ──► plain.Write
        commits and      fixed set of    frame by frame:   text
        file changes     buildings       files, states,
                                         scale
```

The history can also come from an `https://` address (`source.Open` clones it into a temporary
folder first, then reads it the same way) or from a history file written by `repolapse export`
(`histfile.Decode`, which gives the same `history.History` without Git). Everything after the
history is the same for the three. See [`history-format.md`](history-format.md).

## 1. Reading the history (`internal/history`)

- One `git log` gives the commits in replay order (oldest first), with author, date and
  committer time. Authors are counted as `git shortlog -sn` counts them, so a `.mailmap` is
  honoured.
- One `git diff-tree --stdin` gives, for every commit, the files it adds, modifies and deletes.
  Each commit is diffed against the **previously replayed commit**, not against its parent. For
  a linear history the two are the same; for merges this keeps the replayed tree equal to the real
  tree of every commit.
- The program writes the list of commits to `git` and reads the answer at the same time, so large
  histories do not deadlock.
- `--since` cuts into the middle of a history: the parent's tree becomes the list of files that
  exist before the first commit (`History.Initial`).

## 2. Choosing the buildings (`internal/plan`)

The plan is computed once, from the whole history, and never changes. Buildings therefore do not
jump around as files come and go.

1. **Peaks.** For every directory, the plan records the most files it ever held, in the subtree
   and directly inside it. Peaks are sampled every `max(1, n/400)` commits, so a directory that
   exists only for a moment (added and deleted again) does not get a building.
2. **Threshold search.** A threshold `T` starts at the peak of the whole repository and shrinks by
   a factor of 1.12 at each try. For each `T` the tree is cut, and the plan whose number of
   buildings is closest to 20 wins. Plans outside 12 to 30 buildings lose against any plan inside
   that range. The search stops when a threshold gives more than 34 buildings.
3. **Cutting the tree with `T`.**
   - A directory heavier than `T` that has subdirectories is split into them. If it also holds
     files directly, those become a separate `dir/*` building.
   - A leaf lighter than 30% of `T` is "small". Small leaves with the same parent (the top of the
     repository counts as a parent) are packed, in name order, into groups of at most `T` files. A
     group heavy enough becomes a building named `parent/[first..last]` (or `parent/(other)` when
     it is the only one; at the top of the repository, `[first..last]` and `(other)`).
   - What is left over, from every parent, is packed again across parents, into buildings named
     `misc/[first..last]` or `misc/(other)`. A remainder lighter than any building joins the last
     of those, and is the `suburbs` building only when there is nothing to join. So `suburbs`
     is never the tallest building: it holds at most a remainder.
4. **Order.** Buildings are sorted by district (the directory that contains them), then by name;
   `suburbs` is last, so neighbourhoods stand together.
5. **Lookup.** A path belongs to the `dir/*` building of its own directory if there is one;
   otherwise to the building of the nearest enclosing directory; otherwise to the last building.

Wherever the order of a set could change the result, the code sorts explicitly, so the plan is
the same on every run.

## 3. The pace (`Schedule`, `ScheduleTime`)

The replay has `FrameCount(seconds, fps) = round(seconds × fps)` frames, at least one. The pace
(`--pace`) decides how that length is shared among the commits; it does not change the number of
frames. Both paces give, for each frame, how many commits have been applied by its end, with one
shared function, `place`: frame `f` is at `t = total × f / frames`, every commit whose start is
at most `t` is applied (at least one, and all of them at the last frame).

**`commits`** (`Schedule`):

- Time is shared equally between commits.
- A silence of more than seven days between two commits adds a bonus of
  `log10(days) × max(1, n/250)`, so long pauses stay on screen a little. The total bonus is scaled
  down if it would exceed a quarter of the number of commits.
- The schedule never decreases, applies at least one commit at the first frame, and ends at the
  total number of commits.

**`time`** (`ScheduleTime`):

- The gap after a commit is the committer time of the next one minus its own, computed in floating
  point so that it cannot overflow; a negative gap counts as zero. A silence is a gap above zero.
  A commit that goes back in time, or has a wrong time, costs at most one capped gap.
- With m silences, none takes more than the share `max(minStillShare, stillMeanFactor / m)` of the
  screen time of all the silences, with `minStillShare` = 2% (held as `minStillDiv` = 50) and
  `stillMeanFactor` = 4: at most four times the mean share of a silence, and never a limit below
  2%. The silences above a common level `L` are cut to it, where `L` makes the longest silence
  take exactly the share `q/p` (4/m below 200 silences, 1/50 from 200 on, as integers). It is
  found by cutting the `c` longest silences for `c = 0, 1, …` with
  `L = q × (sum of the other silences) / (p − q·c)`, until the next longest is not above `L`. The
  sum is made from the smallest silence up, so that one huge time cannot spoil the others.
- The last commit takes the mean silence after the cap, so that it is not applied only on the last
  frame.
- With four silences or fewer there is no cap: the dates are followed as they are. With no silence
  at all (one commit, all at one time, or time that never goes forward) the schedule is that of
  `commits`.
- The starts are scaled so that the replay takes `n` units, as in `Schedule`. The result is a pure
  function of the committer times and the number of frames, and valid for every `int64` time.

**`auto`** (`replay.AutoPace`) builds the `time` schedule on a grid of 12 frames for each second
of the length, whatever `--fps` says, and chooses `time` when no more than 50% of the frames are
still (a frame after the first in which no commit is applied) and the busiest frame holds no more
than 5% of the commits. Otherwise it chooses `commits`.

**`--duration auto`** (`replay.AutoSeconds`) is `5.2 × W^0.25 × N^0.12` seconds, with W the number
of weeks, counted in UTC from the committer time in weeks of 604,800 seconds from the Unix epoch,
that have a commit, and N the number of commits. The result is limited to 0.5 seconds for each
commit, then to 10 to 120 seconds, then rounded to a whole second.

`--pace` and `--duration` are resolved once, on the history that is left after `--since`,
`--until` and the filters, into a number of frames and one of the two paces (`replay.Timing`).

## 4. The city (`skyline.City`)

`Update(frame)` always advances the state, whether or not the frame is drawn later, so skipping a
frame never changes the animation.

- Every commit is applied exactly once. A deleted file leaves its building; an added or modified
  file that the city did not know yet counts as new.
- A building moves through four states: empty, build (about 1.6 seconds), up, demo (about 1.2
  seconds). Building and demolishing events are recorded for the renderer.
- A building that groups sibling directories is named after its largest member at this moment,
  with a `+` when it has company. The name changes only when another member exceeds the current
  one by 25% plus two files.

## 5. The camera (`camera.go`)

The camera is the scale: how many files make one floor. It is kept in hundredths of a file.

- It **never decreases**, and grows by **at most 25%** from one frame to the next.
- Below four files per floor it moves in quarters, from four up in whole numbers. These values
  are exact in floating point, so `ceil(files / scale)` gives the same number whether it is
  computed with integers or with floating point.
- When the tallest building would not fit in the available floors, the target scale rises to the
  next round value (1, 2, 3, 4, 5, 6, 8, 10, 12, 15, 20, 25, 30, 40, ...) at which that building
  fills 80% of the height. The scale then moves toward the target at 5% to 12% per frame, faster
  the more the city overflows, and never closes the whole gap in one frame.
- If the cause of a pull-back disappears (say, a directory of 581 files that lived for one day),
  the target settles on the next round value instead of going all the way.
- When the replay starts in the middle of a history, the first scale frames the city that
  already exists.

The camera exposes whether a pull-back is in progress and how far it has come. It never produces
text: showing the zoom is the job of the renderer.

## 6. Plain output (`internal/plain`)

`--plain` prints every frame as text, at a fixed geometry of 120 by 40 cells (which decides the
number of floors available, 22). The format:

```
FRAME <n> COMMIT <i>/<total> <YYYY-MM-DD> <short-hash>
SCALE <files-per-floor>
BUILDING <name>\t<files>\t<floors>      one per standing building
AUTHOR <name>\t<commits>                the ten busiest, most first
<empty line>
...
SUMMARY
AUTHOR <name>\t<commits>                every author, most first
TOTAL files=<n> commits=<n>
```

The output has no escape sequences and is deterministic. Names that come from the repository
(authors, building names) go through `skyline.Clean`, which turns control characters, and the
invisible characters that change the direction of text, into spaces: a repository is someone
else's data, and must not be able to send commands to the terminal of whoever replays it, or to
break the tab-separated format. The text drawn on the picture is safe by another route: a control
character has no width, so the cell grid never holds one. It is also the contract the tests check:
file totals equal `git ls-tree`, author counts equal `git shortlog -sn`, the scale never goes
down and never grows more than 25% in a frame, and every building has `ceil(files / scale)`
floors.

## 7. Drawing (`internal/cell`, `internal/out/term`, `internal/scene/skyline`)

The picture is a grid of character cells (a rune, a foreground and a background colour).
`City.Render(frame)` fills a grid; `term.Encode` turns the grid into ANSI text. `Render` only
reads: everything that moves is moved by `Update`, and what depends on the frame number alone
(the twinkling of stars, the cars) is a function of it, with randomness from a fixed seed. The
same state and frame always give the same picture, and drawing a frame or not changes nothing.

- **Cells.** Writes outside the grid, or above a clipping row, do nothing. Wide characters take two
  cells and are never drawn half; combining marks take none. Characters of ambiguous width (the
  blocks the skyline is made of) count as one column whatever the locale.
- **Colour.** True colour, 256, 16, or none (`NO_COLOR`, or output that is not a terminal). The
  reduction to 256 and 16 colours picks the nearest entry by squared distance in RGB. One style
  sequence is written per run of equal colours.
- **Sky.** The sky has a clock of its own, which runs toward the time of day of a commit just
  ahead of it. It never runs backward while the replay plays, and the luminance of its zenith and
  horizon changes by at most 8 (on 0 to 255) per frame, so it does not flicker. Sunrise and sunset
  follow the season and move by at most 0.1 hour per frame; the clock moves with them. Night and
  noon have a constant colour, so the clock crosses them at once; dawn and dusk take about a
  second. The commit on show (ticker, billboard, date) is, among those applied in the frame, the
  one whose time of day best matches the sky.
- **Towers.** A tower is `files / scale` floors tall, drawn to an eighth of a row with partial
  block characters, so that a change of scale is a smooth shrink. Height, position and the
  width of the slot a building gets ease toward their targets in `Update`. While the camera
  pulls back, a tower that has not gained a file never grows. The look of a tower (one of six
  roofs, one of four window patterns, width, tone) comes from a hash of its name. A roof is a
  solid silhouette (flat with a unit, antenna, stepped crown, penthouse, sloped crown, telecom
  mast), in the colour of the tower or in steel, on a slab that takes the rest of the body's top row, so it is always joined to the tower
  and never floats above a partial block. Windows light in
  the colour of the author of a commit, at a place fixed by the file's path in relative terms, so
  that they move with the tower when the camera pulls back, and fade in about 1.6 seconds. New
  files flash brighter, deleted files flash red. Buildings under construction show scaffolding
  and, at most one per 40 columns, a crane; demolished ones show rubble.
- **Zoom cue.** There is no caption. The pull-back is seen against something fixed to the world: a
  grid of faint dashed lines across the sky at round numbers of files (1, 2, 5, 10, 20, ...), and
  a ruler of ticks beside the first tower, with numbers when there is room. A line at `k` files
  stands `k * 100 / scale` rows above the street, so it sinks toward the street as the scale
  grows, as a tower of `k` files does. Levels cross-fade when their lines get closer than three
  rows. The cue comes in over three frames, is at full strength while the camera moves, and fades
  out over eight frames after it arrives. It is drawn behind the towers, and uses at most about
  11% of the cells.
- **Text.** The header (name, commit count, date, clock, files and buildings, building news), the
  names under the towers (centred, shortened to fit, never touching, with a bracket for each
  district), the billboard of the ten busiest authors (the author on show is marked even outside
  the top ten), the ticker and, after the replay, a summary. A screen narrower than 60 columns has
  no billboard; below 40 by 14 the picture is one line saying the terminal is too small.

`repolapse -o FILE.png` draws one frame of the replay, to look at it: the picture that stays at the
end, or with `--at DATE` the first frame that shows a commit of that day or later (`replay.Replay.StepAt`).
`--size WxH` sets its size in pixels.

## 8. The player (`internal/out/player`, `cmd/repolapse`)

`repolapse REPO` (the `terminal` command) plays the replay when its output is a terminal (and `--plain` is
not given), and saves it when `-o` is given.

- **Screen.** It enters the alternate screen, hides the cursor and turns off line wrapping, and
  draws each picture from the top-left corner in one write. When it ends, quits, is interrupted,
  fails to write, or panics, it puts everything back, once; a panic is reported after that.
- **Time.** Frame `n` is drawn no earlier than `(n-1)` periods after the start, so the replay takes
  `--duration` seconds whatever the machine. The city is updated at every frame; a frame that is
  more than two periods late is not drawn, so a slow terminal skips pictures but never changes
  what later pictures look like. After the last frame the last picture is held for three seconds
  with the summary on it.
- **Keys.** With a terminal as input the player reads keys in raw mode, without echo: `q` or `Q`
  quits (exit code 0), Ctrl+C interrupts (exit code 130). Esc and arrow keys do nothing. SIGINT and
  SIGTERM interrupt too.
- **Size.** The size of the terminal is read at every frame. When it changes the city re-lays
  itself out (towers glide to their new places), the screen is cleared once, and the replay goes
  on in time. Under 40 by 14 the picture is a one-line message.
- **Colour.** `--color auto|truecolor|256|16|none`; `auto` uses `COLORTERM`, `TERM` and Windows
  Terminal, and none when `NO_COLOR` is set. On Windows the console is switched to virtual
  terminal processing and put back afterwards.
- **End.** After leaving the alternate screen, a finished replay prints one line: repository,
  commits, authors, files and buildings.

## 9. The territory map (`internal/scene/territory`)

`--style treemap` and `--style petri` are one scene with two shapes. Both use the plan of step 2
and the schedule of step 3; `replay.Look` chooses the scene, and every caller (the player, the
files, the web player, the plain output) sees only the `scene.Scene` interface.

- **Tiles.** Each file is a tile with its author, the day and commit of its last touch, and the
  frame of that touch for the flash. A deleted file's tile stays for 0.4 seconds, dark red.
- **Vitality.** Every touch adds one to its territory; the value is halved every 30 days of
  history (by commit dates, so it means the same at any replay speed). Full vitality is the 95th
  percentile of the values of the whole history, sampled once before the replay.
- **Treemap.** The territories with files are cut out of the map by an ordered binary split, by
  the area each needs at the current tile size. A cut never leaves a side thinner than one tile
  with its edge. The tile size is a level that only grows; it grows when the map would take over
  90% of the screen or a territory has fewer places than files. The size of the map eases toward
  1.2 times what it needs.
- **Petri.** Files live on a plane of sites (3 for each of the most files at once). Each
  territory's seed is fixed before the replay, from its mean size. A new file takes the site of a
  file of its colony deleted a moment ago, or the free site next to the colony with the lowest
  score: distance from the seed bent by a smooth noise, plus a fine noise. A site next to another
  colony is never free. The view fits the box of the living sites at any scale up to 4 pixels a
  site, and the scale only shrinks. The ripple and the halo are drawing only, from a noise of
  space and time.
- **Attraction.** Each commit of 2 to 8 territories ties them, and ties are halved every 60
  days. Every 0.2 seconds a colony moves one site along the sum of its forces: its strong ties
  pull it, every near colony pushes it away (less the more they are tied, more when both are
  quiet), the centre of the work (weighted by vitality) draws busy colonies and sends quiet ones
  away, and a noise makes busy colonies wander. It keeps 3 empty sites from the others, and
  slides sideways when blocked.
- **Dish and current.** Only the ellipse inside the plane is used, and colonies near its edge are
  drawn back. The dish turns slowly one way and the other, and two eddies wander over it, turning
  and breathing, so the map never settles. After a move a colony glides to its new place.
- **Panels and scenery.** The panels are the same for every style (`scene.Panels`: header,
  board, calendar, ticker, summary); the calendar and the billboard are the city's own code
  (`skyline.CalendarPanel`, `skyline.DrawBoard`). The scenery is each style's own
  (`territory.Scenery`: gaps, flash and fade for the treemap; motion, life, flash and fade for
  the petri dish), parsed by the same `scene.ParseList`.

## 10. The arcade (`internal/arcade`, `internal/arcade/page`)

`repolapse arcade` turns a history into one web page. Go decides what needs the whole history and
writes it as data. The page, in JavaScript, draws and simulates. Nothing here uses a clock or a
random number without a seed, so the same history and options give the same page, byte for byte.

**Intervals and length.** The history is cut in `round(120 × commits^0.2)` equal slices of calendar
time, called intervals: at least 240 and at most 660. An interval lasts at least 60 seconds, so a
history of minutes has fewer. The time of a commit is its committer time, and a commit that goes back
in time falls in the interval of the one before. The arithmetic on times is unsigned, so the ends of
the range of `int64` cannot overflow. The length at speed 1x is `--duration`, from 10 to 600 seconds,
or `auto`: intervals / 8.25 seconds, at most half a second for each commit, at least 10 seconds,
rounded to a whole second.

**People.** Two spellings of a name that differ only by case, by spaces or by one initial between two
names are one person, called by the spelling with most commits. Control characters and the marks that
change the direction of the text are removed from names and subjects.

**Authors view.** A stretch of work of a person is a span, closed by a silence of
`max(14, intervals/22)` intervals. Spans go from the largest, by `commits^0.8 × sqrt(length)`, each in
the first free lane counted from the centre, with 5 intervals free between two spans in a lane.
There are at most 13 lanes of people, and one lane for the commits of the others. With 13 people or
fewer, each has a lane of their own. A dig stops when a lane has no commit for more than 14 days or 10
intervals: the shaft is closed three intervals after the last commit and opens again one interval
before the next. Two lanes are joined by a tunnel when their people change the same file in the same
or the next interval, at least three files in 9 intervals; a commit that changes more than 25 files
joins nothing. The crystals are the changes, in the colour of the type of file: code, tests,
documents, configuration, images and binaries. The width of a shaft is `ladder + c × sqrt(commits
nearby)`, with one `c` for the whole picture, the largest that fits.

**Sediments view.** The files are put in 14 groups of folders with the plan of the city (section 2).
When there are more than 2,600 files at one time, one block stands for `ceil(peak / 2600)` files, and
a file is kept when its FNV-1a hash is a multiple of that number. Of the changes of an interval, only
the last of each file is kept. An interval with changes lasts `1 + 0.3 × log2(1 + changes/2)`, one with
commits and no change 0.5, and the intervals with no commit share a small part, at most 30% of the
whole. The people go to the folder they work on most, the cannons fire one folder at a time, in three
ways (straight down, flat to the next shaft, or in an arc), and when the shots are late the history
slows, by at most 10% of its length, until they catch up.

**Keywords.** A subject is cleaned (addresses, numbers of issues, merges, reverts), its prefix counts
more, and the rest gives words and pairs. For a person and a stretch of work, a word scores
`weight^0.8 × (ln(commits / commits with the word) + 0.6)`, less when one commit only has it or the
person had it just before. A word is not taken again at once. Names of authors,
numbers, hashes, addresses and file names are left out. So are general words, in one list for English
and one for Italian (`stopwords_en.txt`, `stopwords_it.txt`), in two groups: words that are never used
(adverbs, adjectives, pronouns, verbs of commit messages in all their forms) and general nouns
(`command`, `text`, `information`), which are not used alone but may be part of a pair with a word that
is not general (`expire command`, `text properties`). A pair of two general nouns, and a pair with a
word of the first group, are left out.

Where the keywords are chosen: in Go for the authors view, and in the page for the sediments.
For the authors, a shaft holds at most 4 keywords and all the shafts 14 in any 40 intervals, which does not depend on the
length. For the sediments, the number depends on the length (about 1.7 for each second), so Go writes all the candidates
(interval, group, person, text and score, in the order Go took them) and `chooseKeywords` in `sediments.js` takes from
them with the rules of a budget in the time of the show, a few for each moment and no repeated shaft or text close in
time. The length of the page is in the arguments, so a length chosen in the panel gives the same words as a page made with
that `--duration`. `testdata/keywords-expected.json` holds what the Go code chose before the change, for three histories and
three lengths, and a Node test checks that the page chooses the same.

**The highlight.** `--highlight NAME` keeps one person in colour and turns the others grey, with the
same brightness. The person always has a shaft: their spans are placed before the others, and the
others go round them. They always have a place on the walkway while they work. The commits, the
blocks, the keywords and the length do not change.

The highlight chosen in the page (the panel, or `#highlight=`) only changes the colours and the place on the walkway:
the lanes are those of the data, so a person with no lane of their own stays in the shaft of the others. Only the option
gives a person a shaft. The length chosen in the page changes the time of the intervals and the sediments keywords,
nothing else; the data of the authors view does not depend on it. Parts that are turned off (`--hud`, `--scenery`, or the
panel) are not drawn, and the state of the simulation never depends on them. The settings are read, written and
checked in `settings.js`, which does not touch the page, so that Node tests it.

**The page.** The world advances in steps of 1/60 of a second, whatever the rate of the screen. The
time of each frame, times the speed, is paid in whole steps, at most eight in a frame, so a stall does
not skip a step. Speed changes how many steps are made, not the steps. The particles use a generator
with a seed, which starts again after each jump. A jump goes to a place from the start and gives the
state that playing would give, except for the order of the blocks. The page is one file: the data is
JSON in gzip in base64, in an element that is not run, and a content security policy lets in only its
one script and its one style, by their hashes, and the font, as data.

## Known limits

- All file changes are held in memory. This is fine for histories like Go's (about 70,000 commits
  in the full clone), but a streaming mode would be needed for the very largest ones, such as the
  Linux kernel's.
- On histories with many merge commits, loading is slower: the time is spent in `git`, not here.
- The sky is scenery. Its clock never runs backward, so it cannot follow the real time of day of
  every commit; the date and time in the header are the data.
