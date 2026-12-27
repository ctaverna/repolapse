# repolapse

[![CI](https://github.com/ctaverna/repolapse/actions/workflows/ci.yml/badge.svg)](https://github.com/ctaverna/repolapse/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Replay the history of any Git repository in your terminal: as a city skyline, a treemap or
colonies in a petri dish.

![Bitcoin from 2009 to 2012 replayed three times: as a city skyline, as a treemap and as colonies in a petri dish](docs/three-views.gif)

The commits play in order and the project grows on screen: files appear, change and go quiet, and
every author has a colour. Choose how to draw it with `--style`: a **skyline**, where directories
are buildings that rise floor by floor; a **treemap**, where files are tiles on a map; or a
**petri** dish, where groups of files are colonies that grow and drift. One binary, reading
`git log`; no server. A history can also be shared as a file and played in the browser (see below).

*Above: the first years of Bitcoin, from 2009 to 2012, in each view, five seconds each. A normal
replay lasts from 10 seconds to two minutes, by the size of the history.*

More histories, each with a note on what to watch, are in the
[gallery](https://ctaverna.github.io/projects/repolapse/gallery/?utm_source=github).

## Install

You need [Git](https://git-scm.com) on your `PATH`: repolapse runs it to read the history.
Then pick one way.

### macOS and Linux: Homebrew

```bash
brew install ctaverna/tap/repolapse
```

### Windows: Scoop

```powershell
scoop bucket add ctaverna https://github.com/ctaverna/scoop-bucket
scoop install repolapse
```

Use [Windows Terminal](https://aka.ms/terminal); the old console window is not supported.

### Any system: Go

```bash
go install github.com/ctaverna/repolapse/cmd/repolapse@latest
```

You need Go 1.24 or later. The binary goes to `$(go env GOPATH)/bin`, which must be on your `PATH`.

### Any system: a downloaded binary

Download the archive for your system from the
[releases page](https://github.com/ctaverna/repolapse/releases), check it against `checksums.txt`,
and put the file anywhere on your `PATH`. It is a single static file.

On macOS, a file downloaded by hand needs this once, because it is not notarized (Homebrew does
it for you):

```bash
xattr -d com.apple.quarantine repolapse
```

## Try it

```bash
repolapse /path/to/any/repo
```

The replay takes from 10 seconds to two minutes, by the history (see [Pace and length](#pace-and-length)). The last picture then stays on screen for three seconds, with a
summary on it. Press `q` to quit at any time; Ctrl+C works too.

You need a terminal of at least 80×24 (120×40 looks best) and, for the full colours, one with true
colour support. On Windows, use [Windows Terminal](https://aka.ms/terminal); the old console
window is not supported.

Some histories worth watching (each name is a local clone of that project):

```bash
repolapse go --until 2012-03-29T00:00:00          # Go, up to Go 1.0
repolapse vim                                     # Bram Moolenaar, then the community
repolapse cpython --until 2000-01-01T00:00:00     # Guido van Rossum in the 1990s
repolapse sqlite --until 2010-01-01T00:00:00      # D. Richard Hipp's first decade
```

You can also give the address of a public repository, with no clone of your own:

```bash
repolapse https://github.com/golang/go --until 2012-03-29T00:00:00
```

repolapse clones it into a temporary folder, without file contents, and removes the folder when it
ends. Only `https://` addresses of public repositories are accepted. Nothing is ever asked for a
password, and an address with a user name or a token in it is refused.

Give dates with a time, as above. `git log --until 2012-03-28` means "28 March at the current time
of day", so a date-only window can give a different number of commits depending on when you run it.

## Commands and options

```
repolapse [terminal] [options] REPO
repolapse arcade [options] REPO
repolapse export [options] REPO
repolapse stats [options] REPO
repolapse help [COMMAND]
```

`terminal` is the command that draws a history with characters, and the one you get when the first
word is not the name of a command: `repolapse REPO` is `repolapse terminal REPO`. Without `-o` it
plays the replay; with `-o FILE` it saves what would be shown, as a video, an animated image or one
picture (see [Save a video, a GIF or a picture](#save-a-video-a-gif-or-a-picture)). A folder with the
name of a command is given as a path: `repolapse ./terminal`. `repolapse help` lists the commands,
and `repolapse COMMAND -h` the options of one of them, in groups.

`REPO` is a local folder, the `https://` address of a public repository, or a history file made by
`repolapse export` (see below). Every command takes its options before, between or after `REPO`.

Options of `terminal`. Those marked *with `-o`* or *without `-o`* are refused, with exit status 2 and
before the history is read, where they do nothing.

| Option | Default | What it does |
|---|---|---|
| `--since DATE`, `--until DATE` | whole history | the window to replay, passed to `git log` |
| `--only PATTERN` | everything | keep only the files that match (see [Some of the files](#some-of-the-files)) |
| `--exclude PATTERN` | nothing | leave out the files that match |
| `--style NAME` | `skyline` | how the history is shown: `skyline` (the city), `treemap` or `petri` (see [What you see](#what-you-see)) |
| `--scenery LIST` | `all` | what is drawn besides the data: `all`, `none`, or a list of the style's own (below) |
| `--hud LIST` | `header,board,calendar,ticker` | which panels are drawn, the same for every style: `all`, `none`, or a list of `header`, `board`, `calendar`, `ticker`, `summary` |
| `--highlight NAME` | none | draw the author called NAME in their colour and every other author in grey, in every style, on the board, the ticker and the traffic. The whole name, any case, as in the history after `.mailmap` and after the filters; an unknown name exits with status 1. It has no visible effect with `--color none`, and does not change `--plain` |
| `--duration SECONDS` | `auto` | length of the replay in seconds, or `auto` to take it from the history (see [Pace and length](#pace-and-length)) |
| `--pace PACE` | `auto` | how the screen time is shared among the commits: `commits`, `time` or `auto` (see [Pace and length](#pace-and-length)) |
| `--fps N` | 24; 12 for a GIF | frames per second: 1 to 60 for an MP4 and a PNG, 1 to 50 for a GIF |
| `--color MODE` | `auto` | *without `-o`.* `auto`, `truecolor`, `256`, `16` or `none`; `auto` looks at `COLORTERM`, `TERM` and `NO_COLOR` |
| `--plain` | | *without `-o`.* print the frames as text instead of drawing them (this is also what happens when the output is not a terminal) |
| `-o FILE` | | save what would be shown to `FILE`; its extension, in any case, chooses the format: `.mp4`, `.gif` or `.png`. Anything else, and `-o -`, is refused with exit status 2 |
| `--size SIZE` | `1080p`; `800x448` for a GIF | *with `-o`.* the size in pixels, as `WxH` or a name (below). From 640x384 to 3840 on a side; both sides even for an MP4 |
| `--font FILE` | none | *with `-o`.* a TrueType or OpenType font (`.ttf`, `.otf`, `.ttc`) for the characters that the built-in font does not have (below) |
| `--at DATE` | the end | *with `-o FILE.png`.* `YYYY-MM-DD`: the picture is the first frame that shows a commit of that day or later |
| `--clone-timeout DURATION` | `2m` | the longest time to clone a repository given as an address |
| `--version` | | print the version |

The panels are the header on top (name, date, counts), the billboard of the busiest authors, the
calendar of the year, the ticker on the last row (the commit on show) and the summary while the
last picture is held. The scenery is what each style draws to look alive, and can be left out:

| Style | `--scenery` names |
|---|---|
| `skyline` | `trees` (the avenue), `weather` (rain, leaves, snow, clouds), `traffic` (the cars) |
| `treemap` | `gaps` (the space between tiles; only while tiles are 3 pixels or more, so early on and in small histories), `flash` (a tile lights up when its file changes), `fade` (an untouched tile turns grey with time) |
| `petri` | `motion` (the forces and the current), `life` (wobbling edges, specks around busy colonies, the breathing rim), `flash`, `fade` |

Keys: `q` quits; Ctrl+C quits with exit code 130. The terminal is always put back as it was,
whatever way the program ends. If you resize the window, the picture adjusts and the replay goes on.

### Some of the files

`--exclude` leaves out files that say little, such as vendored or generated ones, and `--only`
replays a part of the repository. Both can be given more than once; `--exclude` wins over `--only`.

```bash
repolapse --exclude vendor --exclude '*.pb.go' my-repo
repolapse --only src/runtime --exclude testdata go
```

The picture is laid out on the files that are left, and the counts, the authors and their colours
follow them. A commit that changes none of them is not shown, and neither is a commit
with no changes at all, as most merges are.

A pattern looks like a line of `.gitignore`. Quote it, so that your shell does not expand it:

| Pattern | What it matches |
|---|---|
| `vendor`, `*.pb.go` | with no `/`: a file or a folder of that name, at any depth |
| `vendor/` | only a folder, at any depth |
| `src/gen`, `/vendor` | with a `/` before the end: from the root of the repository |
| `**/testdata`, `src/**/gen` | `**` is any number of folders, or none |
| `*`, `?`, `[a-z]`, `[!a-z]` | inside a name: any characters, one character, one of a set, one not in it |
| `\*` | the character after the backslash, as it is |

A folder that matches takes everything in it. Upper and lower case differ. The options work for
`terminal`, `stats` and `export`, and for a history file; in an anonymized one, the names to
match are the labels.

### One author

`--highlight NAME` draws one author in their usual colour and every other author in grey, in the
skyline, the treemap and the petri dish, and on the board, the ticker and the traffic. It follows
one person's work without changing what is replayed:

```bash
repolapse --highlight "Ada Lovelace" my-repo
repolapse --only src --highlight "ada lovelace" my-repo   # any case, but the whole name
```

The name is the author's whole name, in any case, as the history gives it (after `.mailmap`). When
the history has the name in two spellings that differ only by case, both are highlighted. It is
looked up after the filters, so an author with no commit left is unknown. With `--color none` there
is no colour to turn grey and the option has no visible effect. `--plain` is not changed. The
`arcade` command takes the same option, and shows the author in both views of its page.

### Pace and length

`--pace` chooses how the length of the replay is shared among the commits. The length itself is
`--duration`; the pace does not change it, nor the number of frames.

| `--pace` | Screen time |
|---|---|
| `commits` | the same for every commit, with a small bonus for a silence of more than seven days. This is the pace of the versions before `--pace` existed: give it, and `--duration 60`, to get their replay |
| `time` | follows the committer times: a quiet month looks quiet and a busy week looks busy. No silence takes more than 2% of the replay (with fewer than 200 silences, no more than 4 times the mean silence; no cap at all with 4 silences or fewer), so a gap of years does not hold the picture; every silence below that keeps its proportions |
| `auto` (the default) | `time` when it gives a lively picture, that is when no more than half of the frames are still and no more than 5% of the commits come in one frame, and `commits` otherwise (a very small history, or one imported in a day) |

`--duration auto` takes the length from the history: about `5.2 × W^0.25 × N^0.12` seconds, with W
the weeks that have a commit and N the commits, at most half a second for each commit, then
between 10 and 120 seconds, in whole seconds. A few months come out at about 15 to 30 seconds and
decades at one to two minutes. It is worked out on the history that is left after `--since`,
`--until` and the filters, and is the same on every run. The picture held at the end of the replay
(3 seconds, 12 with the summary) is not counted in the length.

```bash
repolapse --pace time my-repo
repolapse --pace auto --duration auto my-repo   # says what it chose, on a terminal
```

On a terminal, when `auto` was used, one line says what it chose before the picture, for example
`replay: 49 s (auto), pace by time (auto)`. Nothing is added to the output of `--plain`.
Both options work for the files `-o` writes and for a history file, with its pace taken from the committer
times it holds; `export` and `stats` do not take them, and a history file does not record them.
The pace follows the committer time of each commit; the date shown on screen is the author date.

### Numbers only

`repolapse stats` prints the size of a history without drawing anything: commits, authors, files
and the first and last commit. It takes `--since`, `--until`, `--only` and `--exclude`. Use it
to choose a window, or to try a pattern, before a replay.

```bash
repolapse stats --since 2010-01-01T00:00:00 --until 2012-03-29T00:00:00 go
```

### Export a history

`repolapse export` writes a history as a JSON file, which every command above then accepts in place
of a repository. The file is small (Go, 69,000 commits, is 4.5 MB compressed) and holds no email
addresses, no full hashes and no local path.

```bash
repolapse export -o go.json.gz https://github.com/golang/go
repolapse go.json.gz                                   # replay it, no Git needed
repolapse export --anonymize -o shape.json.gz my-repo  # share the shape, not the names
```

A name ending in `.gz` is compressed. `--anonymize` replaces author names, directory and file names
and commit subjects by labels (`Author 1`, `dir-05`, `file-12`); the picture keeps its shape, but
its colours change, because they come from the names. Without it, names and paths are written as they
are. With `--only` or `--exclude` the file holds only the files and the commits that are left, and
does not say that something was left out. `--max-commits N` stops, instead of writing, a history with more commits. The format is
described in [`docs/history-format.md`](docs/history-format.md).

### Save a video, a GIF or a picture

`-o FILE` saves what the replay would show: an MP4 video, an animated GIF, or one PNG picture. The
program draws every picture itself, from the same frames as the web player, so no terminal is
recorded and the result does not depend on yours. The extension of the file, in any case, chooses
the format. Everything else is the command you already use to play the replay, with the same
options.

```bash
repolapse -o go.mp4 go                                 # 1080p, 24 frames a second
repolapse -o petri.gif --style petri my-repo           # 800x448, 12 frames a second
repolapse -o story.mp4 --size vertical --until 2012-03-29T00:00:00 go
repolapse -o end.png go                                # the picture that stays at the end
repolapse -o then.png --at 2012-01-05 go               # the first frame on or after a day
```

The file is written under a temporary name next to it and renamed when it is complete, so an error
or Ctrl+C leaves no partial file and an existing `FILE` as it was. A `FILE` that exists is replaced.
`--color` and `--plain` are not taken with `-o`: the file always has full colours.

A PNG is one picture drawn as a frame of the video is, in 1920x1080 unless `--size` says otherwise
(any size from 640x384, odd sides included). Without `--at` it is the final picture, with the
summary on it unless `--hud` is given; with `--at DATE` it is the first frame that shows a commit with an
author date of that day or later (the date in the header is never before it), so a day without commits gives the frame of the next one. A date
after the last commit exits with status 1 and says the last date. `--fps`, `--duration` and `--pace`
are taken, since they decide the frames and the picture is one of them; the defaults of an MP4 are
used. The same input, options and version give the same picture on every system.

| `--size` name | Pixels | Cells |
|---|---|---|
| `1080p` | 1920x1080 | 160x45 |
| `720p` | 1280x720 | 160x45 |
| `square` | 1080x1080 | 90x45 |
| `vertical` | 1080x1920 | 90x80 |

The picture is laid out on a grid of characters like the one in the terminal: a cell is the shorter
side divided by 45 high, rounded down to an even number and never less than 16, and half of that
wide. A size that is not a whole number of cells gets a black margin, and the file has exactly the
size you asked for. Every frame of the replay and of the picture held at the end is in the file,
once and in order, however slow the machine is, and the same input, options and version give the
same GIF byte for byte on every system. An MP4 is the same picture, but its bytes depend on the
version of ffmpeg.

- **MP4 needs ffmpeg.** repolapse runs the `ffmpeg` it finds in your `PATH`, and does not download
  it. It needs the `libx264` encoder, which the usual builds have. Install it with
  `brew install ffmpeg` (macOS), `scoop install ffmpeg` or `winget install ffmpeg` (Windows), or
  `sudo apt install ffmpeg`, `sudo dnf install ffmpeg` (Linux). Without it the command stops
  before reading anything, with exit status 127 and this advice. The video is H.264 in 4:2:0, at a
  constant rate and tagged as BT.709, with the index at the start of the file so that it plays
  while it loads, and no sound. There is no option for the quality.
- **A GIF needs nothing.** repolapse writes it by itself, one frame at a time, so a long replay does
  not take more memory. Each frame holds only what changed. A GIF grows by about 0.2 to 0.3 MB for
  each second, so with `--duration auto` it is at most 20 seconds long (the line on the standard
  error says so); give `--duration` to ask for more. An MP4 with `--duration auto` has the length
  of the replay.
- **Names are in the pictures.** The names of authors and files are drawn as they are in the
  history. To publish a file without them, write the history with `repolapse export --anonymize` and
  draw that file instead.
- **Characters.** Block and line characters are drawn as rectangles, as in the web player, so
  neighbouring cells meet exactly. Other characters are drawn with the built-in font, Go Mono, which
  has Western Latin, but not Chinese, Japanese, Korean or Arabic. A character
  that no font has is drawn as an empty box, and one line at the end says how many different
  characters were missing. Give `--font` a font that has them: its first font is used (the first of
  a collection), and only for the characters the built-in font does not have. Fonts of the system
  are never looked for, since the result would change with the machine. A file that is not a font
  exits with status 1 before the history is read.
- **Progress and interruption.** On a terminal the standard error shows the percentage on one line, and
  at the end one line gives the file, its size in pixels, its length (not for a PNG) and its weight. The standard
  output stays empty. Ctrl+C stops with exit status 130, with no ffmpeg left running.

### In the browser

A history file plays in a web page too, with the same picture: the program is compiled to
WebAssembly and runs in your browser, so a file never leaves your machine unless you put it online.
The player is at <https://ctaverna.github.io/repolapse/play/>. Choose a file, or drop one on the
page, or give the address of one that is online:

```
https://ctaverna.github.io/repolapse/play/?src=https://example.org/go.json.gz
```

[`docs/web-player.md`](docs/web-player.md) lists what the address can say (`duration`, `fps`, `t`,
`loop`, `embed`, and `exclude`, `only` and `highlight`, which are the flags of the same name), how to put a player in another page, and how to build it.

### The arcade page

`repolapse arcade REPO` makes a web page that replays the history as a pixel-art mine, and opens it
in your browser. Time goes down. There are two views, and the page has both:

- **Authors.** Each shaft is a person. A shaft is wide when there are many commits in those days,
  and closed in solid rock after a long pause. The crystals in the walls are the changes, in the
  colour of the type of file, and words from the commit messages show what the work was about.
- **Sediments.** Each block is a file, in the shaft of its folders. The people stand on a walkway
  and fire the changes with cannons. A block that is changed goes to the top, white hot. The others
  sink, cool and become fossils.

<img src="docs/arcade-authors.png" width="480" alt="Redis in 2015 as a mine: a shaft for each person, with crystals, ladders and words from the commit messages">
<img src="docs/arcade-sediments.png" width="480" alt="Redis in 2015 as sediments: a block for each file, hot at the top and cold at the bottom">

*Above: the history of Redis, in the two views.*

```bash
repolapse arcade my-repo                       # make the page and open it
repolapse arcade -o mine.html --style sediments my-repo
repolapse arcade --highlight "Ada Lovelace" my-repo
```

The page is one file. It works from disk, with no network, and it makes no request. Without `-o`
it is written in a new folder of the temporary folder of your system, which only you can read, and
the program says where. With `-o FILE` (a name ending in `.html` or `.htm`) it is written there and
not opened. The same history and options give the same page, byte for byte.

**The page holds the names of the authors and of the files, and the subjects of the commits, as they
are in the history.** To share a page without them, write the history with
`repolapse export --anonymize` and make the page from that file. A page of an anonymized history has
no keywords.

| Option | Default | What it does |
|---|---|---|
| `-o FILE` | | write the page to `FILE` (`.html` or `.htm`, in any case) and do not open it. A video, a GIF or a picture is made by `repolapse terminal -o` |
| `--style authors\|sediments` | `authors` | the view on show first |
| `--duration SECONDS` | `auto` | the length at speed 1x, from 10 to 600 seconds, the same for both views. `auto` is about 8 intervals a second, at most half a second for each commit |
| `--highlight NAME` | | keep one author in colour and turn the others grey, in both views. The whole name, in any case, as in the history; an unknown name is an error, as in the replay |
| `--hud LIST` | `all` | the panels the page draws at the start: `all`, `none`, or a list of `header`, `names`, `words`, `legend`, `ticker`, `map`. The page can turn each on or off |
| `--scenery LIST` | `all` | what the page draws besides the data at the start: `all`, `none`, or a list of `lights`, `particles` |
| `--since`, `--until`, `--only`, `--exclude`, `--clone-timeout` | | as in the replay |

`--hud` and `--scenery` take lists as in the replay, and a name that only the terminal has (such as
`board`) is an unknown name. There are no `--pace`, `--fps`, `--color` and `--plain`: in the arcade the depth
is the calendar.

In the page: space plays and pauses, left and right move by one second, `Home` goes to the start
and `f` is full screen. Point at a shaft, a pause or a block to see what it is. The page works in the
current Chrome, Edge, Firefox and Safari. Without WebGL 2 it shows the same picture with no light
effects. The picture takes the height of the window that is left under the bar and the text, down to
480 pixels wide; below that the page scrolls. How it is computed is in [`docs/algorithms.md`](docs/algorithms.md).

#### The panel

The gear button in the bar opens a panel over the picture, at the lower right. Escape, a click outside
or the gear closes it. A choice applies at once, and the place and the play or pause stay. You can use it
with the keyboard alone. It holds, in this order:

- **View**: authors or sediments (the buttons in the bar do the same).
- **Length**: automatic, 30, 60, 120 or 300 seconds, and the length the page was made with if it is another.
  A length chosen here gives the same replay, with the same words, as a page made with that `--duration`.
- **Highlight**: nobody, or one of the authors who have a shaft, the ones with most commits first, and the
  person of `--highlight`. It does what `--highlight` does to the colours, in both views, and the person has
  a place on the walkway while they work. It does less than the option: the shafts stay where they are, so a
  person who has no shaft of their own is still drawn in the shaft of the other authors, and only
  `--highlight` gives a person a shaft whenever they work. "Nobody" gives the colours back.
- **Speed**: 0.5x, 1x, 2x or 4x.
- **Panels** and **Scenery**: the names of `--hud` and `--scenery`. A part that is off is not drawn, and the
  replay is the same with it on or off. The map is only in the authors view. Without WebGL 2 the lights are
  off and the switch says so.
- **Back to the defaults**: every setting but the view goes back to what the page was made with.

The address keeps the choices, so a link opens the page as you left it. After `#`, with `&` between them:
`style=authors|sediments`, `duration=auto` or 10 to 600, `speed=0.5|1|2|4`, `highlight=NAME` (any case; empty for
nobody), `hud=LIST`, `scenery=LIST`, and `t=SECONDS` to start at that second, paused. A value of any other kind is
ignored. A setting that is the default of the page is not written, a choice does not add an entry to the history
of the browser, and the first choice removes `t`.

## What you see

The three views draw the same data with the same colours: every author has one, and it is the
colour on the board of busiest authors. The panels are the same in every view (see `--hud`):

- **The panels.** The header shows the repository, the commit count, the date, the clock and the
  number of files; a board lists the busiest authors; a calendar shows the days of the year with
  commits; the ticker at the bottom shows the commit on show. Every commit is applied exactly once, and long silences in a history get a little extra
  screen time, so that early, sparse years stay readable.

### Skyline

The default view. How to read it, in one line each: a building is a directory, a floor is a number
of files (the ruler beside the city says how many), a lit window is a commit, and its colour is the
author's colour.

- **The city.** Every directory is a building. A big directory is split into its subdirectories;
  small ones share a building, so there are about twenty in all (twelve to thirty for unusual
  repositories). The plan is made once, from the whole history, so buildings never jump around as
  files come and go. A building that holds several directories is named after the biggest of them
  at that moment.
- **Floors are files.** The scale is files per floor, and it never goes down. When the tallest
  building would not fit, the camera pulls back by at most 25% a frame and every building gets
  shorter. There is no caption for it: you see it against faint horizontal lines in the sky and a
  ruler of ticks beside the city, at round numbers of files, which sink as the city shrinks.
- **Windows are commits.** A commit lights windows in the colour of its author. A new file flashes
  bright; a deleted one flashes red before going dark. Buildings that appear go up under
  scaffolding (and a crane, where there is room); buildings that empty out come down in rubble.
- **The sky.** It runs through day and night as the replay goes, following the times of day of the
  commits loosely and smoothed so that it never flashes. It is scenery, not data: the real date
  and time of the commit on show are in the header, with the number of buildings.

### Treemap and petri

`--style treemap` and `--style petri` show the same history as a map. The groups of files are the
same as the city's buildings; each is a territory, with its name and its number of files written
on it, and each file is a tile in the colour of the author who touched it last. A tile flashes when
its file is added or changed, turns dark red for a moment when it is deleted, and turns grey as
time passes without anyone touching it (mostly grey after a year), so what is still worked on
stands out.

- **Treemap.** Each territory is a rectangle of tiles, laid out in a fixed order so that none jumps
  to the other side of the map. The map starts small in the middle and grows; when it would no
  longer fit, the tiles get smaller (4×4 pixels, then 3×3, 2×2, 2×1, 1×1, then a pixel for several
  files) and the map shrinks and grows again. The label bar of a busy territory takes the colour
  of its busiest recent author.
- **Petri.** Each territory is a colony of bacteria in a round dish. It grows from a fixed seed
  into an irregular patch: a new file takes the free place next to its colony nearest the seed,
  bent by a noise, so the patch grows in lobes. Two colonies never touch. Colonies whose files
  change in the same commits pull each other and drift together, so the parts of the code that
  are tied end up side by side; the others push each other away, so when work moves on,
  colonies part again. Busy colonies gather around the centre of the work; quiet ones are
  pushed out to the edges. A slow current turns the dish and eddies wander over it, so it never
  settles. Colonies glide, and the view pulls back smoothly as they spread. A busy colony has a
  bright rim that breathes, wobbling edges, and specks of its colour around it. A small colony
  has its label beside it.

How busy a territory is (its vitality) counts the changes to its files, halved every 30 days of
history.

```bash
repolapse --style treemap go
repolapse --style petri --hud header,ticker --scenery motion,fade go.json.gz
```

[`docs/algorithms.md`](docs/algorithms.md) explains how all of this is computed.

## Good to know

- **It never reads file contents**, only commits and trees (`git log`, `git diff-tree`,
  `git ls-tree`). A blobless clone (`git clone --filter=blob:none`) is enough, and much smaller;
  repolapse does not make Git fetch anything from it.
- **Authors are counted as Git counts them**, like `git shortlog -sn`: someone who committed under
  two spellings appears twice, unless the repository has a `.mailmap`.
- **The whole history is read before the replay starts**, and kept in memory. Go's, 69,000 commits,
  takes about five seconds on a laptop. For a history of millions of commits, replay a window with
  `--since` and `--until`.
- **The sky is not a measure.** Its clock only moves forward, so it cannot show the real hour of
  every commit; it follows them loosely. Read the time in the header, not in the sky.
- **Small terminals.** Under 40×14 the picture is replaced by a message; under 60 columns there
  is no billboard.
- **Colours look wrong?** Try `--color 256` or `--color 16`. `NO_COLOR=1` draws with characters only.

## Plain mode

`--plain` prints every frame as text: the format a program can read, and handy for tests. There
are no escape sequences. Names that come from the repository (authors, directories) can hold
anything, so control characters in them (an escape, a bell, a tab, a line break) are written as
spaces: a repository cannot send commands to your terminal, and cannot break the format.

The number of frames and the `COMMIT i/total` of each frame follow `--duration` and `--pace`, which
both default to `auto`, so they depend on the history. A script that needs the same frames on every
history, or the schedule of the versions before `--pace` existed, gives `--duration 60 --pace commits`.

```
FRAME <n> COMMIT <i>/<total> <YYYY-MM-DD> <short-hash>
SCALE <files-per-floor>
BUILDING <name>\t<files>\t<floors>
AUTHOR <name>\t<commits>
```

Each frame has one `BUILDING` line per standing building and up to ten `AUTHOR` lines. After the
last frame come `SUMMARY`, every author, and `TOTAL files=... commits=...`. The geometry is fixed
at 120×40, which decides how many floors fit.

With `--style treemap` or `--style petri`, `SCALE` and `BUILDING` are replaced by:

```
TILE <scale>
TERRITORY <name>\t<files>\t<vitality>
```

`<scale>` is the size of a tile in pixels (`4x4`, `2x1`), or `1/N` when a pixel stands for N files;
in a petri dish it is the pixels a file takes a side, such as `1.38`. `<vitality>` goes from 0 to 100.

## Where it comes from

repolapse started as a benchmark. I asked five open-weight models on Amazon Bedrock to write this
program from the same brief, with one round of code review, and wrote about it in
[*"Amazon Ergo vs 4 open-weight rivals: watch them build a city from git logs"*](https://ctaverna.github.io/ergo-skyline/?utm_source=github).
The brief, the reviews, the harness and every model's program are in
[repolapse-lab](https://github.com/ctaverna/repolapse-lab/tree/2026-12-ergo-open-weight/benchmarks/2026-12-ergo-open-weight).

The first version was the single Python file that Amazon Ergo 1.0 wrote in that test; it is
tagged [`v0-python-ergo`](https://github.com/ctaverna/repolapse/tree/v0-python-ergo). This is a
rewrite in Go: one static binary that is easy to install, with a history loader that runs one
`git log` and one `git diff-tree` however many merges there are, and tests for every part.

## Building and testing

```bash
git clone https://github.com/ctaverna/repolapse.git
cd repolapse
go build -o repolapse ./cmd/repolapse
go test ./...
```

You need Go 1.24 or later and Git. The binary is built with `CGO_ENABLED=0` and runs on macOS,
Linux and Windows.

Some tests are off until you give them something to read:

| Variable | What it enables |
|---|---|
| `REPOLAPSE_TEST_GO_REPO` | tests on the history of Go, up to Go 1.0: set it to a clone of [golang/go](https://github.com/golang/go) |
| `REPOLAPSE_CHECK_PLAIN` | the benchmark's checker, `check_plain.py` from repolapse-lab (needs the one above and `python3`) |
| `REPOLAPSE_PNG_DIR` | writes frames, a pull-back and the roofs as PNG files, to look at (needs the first one for the frames) |

`node --test internal/arcade/page/test/*.test.mjs` tests the simulation of the arcade page, and
`node internal/arcade/page/test/e2e.mjs` plays the page in Chrome (headless, nothing to install).

`go test ./internal/scene/skyline -run Golden -update` rewrites the golden frames after a change
you meant to make.

Bug reports and ideas are welcome as issues. How releases are made is in
[`docs/releasing.md`](docs/releasing.md).

## License

[MIT](LICENSE). The licences of the libraries and of the font that the binary holds are in
[`THIRD-PARTY-LICENSES.txt`](THIRD-PARTY-LICENSES.txt), which the release archives include.
