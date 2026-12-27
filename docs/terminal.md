# The terminal

`repolapse REPO`, short for `repolapse terminal REPO`, draws a history with characters: as a city skyline, a treemap or
colonies in a petri dish. This page has every option, what each part of the picture means, and how to save it as a file.
Which history to replay, and which part of it, is in [`histories.md`](histories.md).

You need a terminal of at least 80×24 (120×40 looks best) and, for the full colours, one with true
colour support. On Windows, use [Windows Terminal](https://aka.ms/terminal); the old console
window is not supported.

## What you see

The three styles draw the same data with the same colours: every author has one, and it is the
colour on the board of busiest authors. The panels are the same in every style (see `--hud`):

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

[`docs/algorithms.md`](algorithms.md) explains how all of this is computed.

## Options

Options of `terminal`. Those marked *with `-o`* or *without `-o`* are refused, with exit status 2 and
before the history is read, where they do nothing.

| Option | Default | What it does |
|---|---|---|
| `--since DATE`, `--until DATE` | whole history | the window to replay, passed to `git log` |
| `--only PATTERN` | everything | keep only the files that match (see [Some of the files](histories.md#some-of-the-files)) |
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

## One author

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

## Pace and length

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

## Save a video, a GIF or a picture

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

## When it looks wrong

- **Small terminals.** Under 40×14 the picture is replaced by a message; under 60 columns there
  is no billboard.
- **Colours look wrong?** Try `--color 256` or `--color 16`. `NO_COLOR=1` draws with characters only.
- **The sky is not a measure.** Its clock only moves forward, so it cannot show the real hour of
  every commit; it follows them loosely. Read the time in the header, not in the sky.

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
