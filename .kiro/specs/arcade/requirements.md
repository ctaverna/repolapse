# Requirements: arcade

Scope: `repolapse arcade` turns a history into a web page that replays it as a pixel-art mine, with
light and particles, in two views: **authors** and **sediments**. It is a second way to look at a
history, beside `repolapse terminal`: the replay, its styles and its files do not change. This is phase 5
of `.kiro/roadmap.md`, and follows the rules of `.kiro/specs/command-tree/`, which comes first.

Out of scope: `-o` with a video, a GIF or a picture (phase 6, which R8 prepares); the arcade in the
web player and in the gallery; views by folder or by branch; sound; other languages than English in
the page; choosing the filters or the highlight inside the page.

Glossary: *page* = the HTML file the command writes. *Interval* = one of the equal slices of calendar
time a history is cut into. *Shaft* = a vertical dig. *Block* = the square of one file in
the sediments. *Heat* = the colour of a block, from the time since its file was last changed. *Step* = one
advance of the simulation, 1/60 of a second. *Pause* = a stretch in which an author has no commit.

## R1. The command

**User story:** as a user, I want one command that shows my repository as a game world.

1. `repolapse arcade [options] REPO` SHALL make the page of `REPO` (a folder, an `https://` address or a
   history file) and open it in the default browser.
2. WITH `-o FILE` it SHALL write the page to `FILE` and open it. `FILE` SHALL end in `.html` or `.htm`, in
   any case; `-o -` and any extension that is not one of these or of the formats of
   `.kiro/specs/arcade-save/` SHALL be refused with exit status 2.
3. WITHOUT `-o` the page SHALL be `repolapse-arcade.html` in the current folder, in place of the page of the
   run before. WHEN a file with that name was not made by `repolapse arcade`, or the folder cannot be
   written, the command SHALL change nothing, name `-o` and give exit status 1. WHEN the folder is in a Git
   repository that does not ignore the file, the standard error SHALL say so. `--no-open` SHALL write the
   page, with or without `-o`, and open nothing; with a picture or a video it SHALL be refused. WHEN no
   browser can be started, the message SHALL say so and give the path, with exit status 0.
4. `--style authors|sediments` SHALL choose the view on show at the start. The default SHALL be
   `authors`. A style of the terminal SHALL be refused with a message that names `repolapse terminal`,
   and the other way round. Both views SHALL always be in the page.
5. The command SHALL take `--since`, `--until`, `--only`, `--exclude`, `--highlight` and
   `--clone-timeout`, with the meaning, messages and exit statuses they have for the replay, and
   `--duration` (R3).
6. It SHALL NOT take `--pace`, `--scenery`, `--hud`, `--fps`, `--color` or `--plain`: an unknown flag, exit
   status 2. In the arcade the depth is the calendar, so there is no pace to choose.
7. An error or Ctrl+C SHALL leave no partial file, and an existing `FILE` as it was. An existing `FILE`
   SHALL be replaced when the page is complete. Ctrl+C SHALL give exit status 130. The standard output
   SHALL stay empty.
8. The help and the README SHALL say that the page holds the names of authors and files and the subjects
   of commits, and that a file made with `export --anonymize` can be used instead.

## R2. The page

**User story:** as a user, I want a file I can keep, move and open without anything else.

1. The page SHALL be one file that works from disk with no network: scripts, styles, font and data
   are inside it. It SHALL make no request, and a content security policy in it SHALL forbid them.
2. It SHALL work in the current versions of Chrome, Edge, Firefox and Safari. WITHOUT WebGL 2 it SHALL
   show the same picture with no light effects.
3. The picture SHALL be 960x540 art pixels, scaled to the window in the ratio 16:9, with the text drawn at
   the resolution of the screen.
4. The page SHALL have: the switch of the two views, which keeps the place in the history; play and
   pause; the position; the speed (0.5x, 1x, 2x, 4x); full screen; and, in the authors view, the button
   of the whole section (R4.8).
5. Keys: space plays and pauses, left and right move one second, `Home` goes to the start, `f` is full
   screen, as in the web player.
6. The address SHALL accept `#style=authors|sediments` and `#t=SECONDS`. A value of any other kind SHALL be
   ignored.
7. WHEN the system asks for reduced motion, the page SHALL start paused.
8. Names, paths and subjects SHALL only ever be shown as text. A hostile history SHALL NOT be able to run
   script, load a file or change the page.
9. The page of every history of the gallery SHALL be under 1 MB.
10. Pointing at a dig, a pause or a block SHALL show what it is: author, dates and commits;
    the length of the pause; the path, the last change and who made it.

## R3. Length

1. `--duration` SHALL be the length at speed 1x, the same for both views: a number of seconds from 10 to
   600, or `auto`, the default. Any other value SHALL be refused with exit status 2.
2. `auto` SHALL give `N / 8.25` seconds, where N is the number of intervals of R3.3, at most half a
   second for each commit, then at least 10 seconds, rounded to a whole second. It is not the `auto` of
   the terminal: the arcade needs more time for a short history, since each change is seen on its way.
3. The history SHALL be cut in `round(120 × commits^0.2)` intervals, at least 240 and at most 660. An
   interval SHALL last at least 60 seconds, so a history of minutes has fewer.
4. The time of a commit SHALL be its committer time, and a commit that goes back in time SHALL fall in
   the interval of the one before. The dates on screen SHALL be those of the intervals, in UTC.
5. The authors view SHALL go through the intervals at a constant speed. The sediments view SHALL
   shorten the intervals with no commit, so that all of them together take at most 30% of the length.
6. The sediments view MAY last up to 10% more than the length, WHEN the shots are late (R5.6).

## R4. The authors view

**User story:** as a user, I want to see who worked, when, and how much.

1. A shaft SHALL be a person. Time SHALL go down, at the same scale for all, with the years marked.
2. The width of a shaft SHALL follow the commits of those days. In a short pause it SHALL be as narrow as
   its ladder. WHEN a pause is longer than 14 days or 10 intervals, whichever is longer, the
   dig SHALL stop: solid rock, closed by planks, with a dashed trail to the place where it goes on.
3. At most 13 people SHALL have a shaft at one time. A shaft MAY be reused by another person after
   the first one stops. The commits of the others SHALL go in one shaft called "other authors",
   and the page SHALL say how many authors there are and how many have a shaft.
4. The crystals in the walls SHALL be the changes, in the colour of the type of file: code, tests,
   documents, configuration, images and binaries. A legend SHALL give the colours.
5. Keywords from the subjects (R6) SHALL be printed in the shaft at their depth, and fade as the dig
   goes on: at most 4 for each shaft and 14 in all in any 40 intervals.
6. A miner in the colour of the author SHALL dig at the bottom of each shaft that is active.
7. Two shafts SHALL be joined by a tunnel WHEN their people change the same files within two intervals.
8. A button SHALL show the whole section, from the surface to the bottom, with names and keywords. It
   SHALL also be shown when the replay ends. A click on the section SHALL go to that depth.

## R5. The sediments view

**User story:** as a user, I want to see which files are alive and which are becoming fossils.

1. A block SHALL be a file, in the shaft of its group of folders. WHEN a file is changed its block SHALL
   go to the top of its shaft, hot; with time it SHALL sink and cool, through sixteen colours. A legend
   SHALL give the ages. A deleted file SHALL crumble.
2. WHEN the history has more than 2,600 files at one time, one block SHALL stand for a fixed number of
   files, chosen in a stable way, and the page SHALL say so.
3. Shafts SHALL open when the first file of a group arrives, widen and narrow with the number of
   files and the activity, and close when they are empty. There SHALL be no empty shaft.
4. The people SHALL stand on a walkway above the shafts, with their names, each behind a small cannon over the
   folder they work on most. They SHALL walk, and never cross the picture in less than 3 seconds at speed 1x.
5. A change SHALL be fired from the cannon of its author, one folder at a time, in one of three ways:
   - the shaft under the cannon: straight down, or a little to the side in a wide shaft;
   - a shaft next to it (its edge less than 60 art pixels away, or 200 with no other shaft in between):
     a flat shot, a little downwards, that enters by the near edge;
   - any other shaft: an arc over the walkway, higher with the distance.
6. No change SHALL be lost. WHEN the shots are late the cannons SHALL fire faster and the history SHALL
   slow down until they are in time.
7. WHEN a cold file is changed, its block SHALL leave its place in the depth and rise, warming, to the top.
   A file is cold after about 200 days, or less in a history shorter than about four years, where all the
   ages of R5.1 are scaled down.
8. Keywords (R6) SHALL be fired by the author with the changes, and fade while they fall.
9. WHEN there are more than 7 authors, at most 6 people SHALL be on the walkway, those at work, plus one
   grey miner called "others" for the changes of the rest.

## R6. Keywords

**User story:** as a user, I want to read what the work was about, without reading the commits.

1. Keywords SHALL be words, or pairs of words, taken from the subjects as written. They SHALL be chosen
   by how much they say about that author in that period, against the whole history.
2. Common words, verbs of commit messages, names of authors, numbers, hashes, addresses and file names
   SHALL be left out, with one list of words for English and one for Italian.
3. The same keyword SHALL NOT come back at once for the same author.
4. A history with no subjects, such as an anonymized one, SHALL have no keywords and no error.
5. Nothing SHALL be sent to any service: the words are chosen by the program.

## R7. People and highlight

1. Two spellings of a name that differ only by case, by spaces or by a single initial between two names
   SHALL be one person, called by the spelling with the most commits. Any other case is for `.mailmap`,
   which is honoured as in the replay. This is for the arcade only: `stats` and the replay do not change.
2. `--highlight NAME` SHALL keep one person in colour and turn the others grey, in both views: miners,
   names, crystals, cannons, shots and keywords. NAME SHALL match any spelling of that person, by the
   rules of the replay.
3. The highlighted person SHALL always have a shaft in the authors view and a place on the walkway while
   they work, also when others would have come first. The commits and the length SHALL NOT change.
4. In the sediments a block SHALL keep its heat WHEN its last change is by the highlighted person, and be
   grey with the same brightness otherwise.
5. An unknown name SHALL give exit status 1 and the message of the replay.

## R8. The same replay every time

**User story:** as a user, I want the same history to give the same show, so that it can be recorded one day.

1. The same input, options and version SHALL give the same page, byte for byte, on every system.
2. The world SHALL advance in steps of 1/60 of a second, whatever the rate of the screen. The state after a
   number of steps from the start SHALL depend on the page alone: no clock, no random number
   without a fixed seed. The speed SHALL change how many steps are made, not the steps.
3. WHEN the tab is hidden or the machine is slow, steps SHALL be made later, never skipped.
4. After a jump to a position, every file SHALL be in the right shaft with the right heat. The order of the
   blocks MAY differ from the one reached by playing.
5. The page SHALL offer to a test, by script, the way to make a number of steps and to read the state.
   Pixels are outside this requirement: they depend on the graphics card.

## R9. Quality

1. The commands that exist SHALL behave as before, and the web build SHALL NOT contain the arcade. There
   SHALL be no new Go dependency and no build tool for JavaScript.
2. The licence of the font SHALL be in the release archives and in the page.
3. On the histories of the gallery the page SHALL be made in less than 2 seconds after the history is
   read, and play at 60 frames a second at 1920x1080 on a recent laptop. `design.md` SHALL list what is
   slower.
4. Tests in Go SHALL cover: the intervals and the length, with times that go back and the extreme values
   of `int64`; the people; the types of file; the pauses; the shafts, with no two people in one at the
   same time; the keywords; the highlight; one golden file of the data; the same bytes twice; hostile
   names; the flags, exit codes and clean up of R1. A fuzz test SHALL build pages from random histories.
5. Tests in Node SHALL cover the simulation of the sediments: at the end every file is in its shaft and
   none is pending, the same state with frames of different lengths, the three shots, the limits of R3.6
   and R5.4.
6. A test in a browser SHALL open a page from disk, play both views, and check that there is no error,
   no request, and no script run by a hostile name.
7. README, `docs/algorithms.md` and the help SHALL describe the command.
