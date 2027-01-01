# repolapse

[![CI](https://github.com/ctaverna/repolapse/actions/workflows/ci.yml/badge.svg)](https://github.com/ctaverna/repolapse/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Replay the history of any Git repository: in your terminal, as a city that grows, or in your browser, as a
pixel-art mine.

![The first years of Bitcoin replayed five times, each with its command: as a skyline, as a mine with a shaft for each author, as a treemap, as shafts of files that sink and cool, and as colonies in a petri dish](docs/five-views.webp)

*The same history, Bitcoin from 2009 to 2012, in the five views.*

The commits play in order and the project grows on screen: files appear, change and go quiet, and every author has a
colour. One binary, reading `git log`; no server, no account, and nothing leaves your machine.

```bash
repolapse my-repo           # in the terminal
repolapse arcade my-repo    # in the browser
```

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

For the terminal views use [Windows Terminal](https://aka.ms/terminal); the old console window is not supported.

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

## Five ways to look at a history

### In the terminal

`repolapse REPO` plays in the terminal, for 10 seconds to two minutes depending on the history. The last picture stays for
three seconds, with a summary on it. Press `q` to quit. `--style` chooses the picture:

| | | |
|---|---|---|
| <img src="docs/terminal-skyline.png" width="290" alt="Bitcoin in 2012 as a skyline: a building for each directory, with lit windows"> | <img src="docs/terminal-treemap.png" width="290" alt="Bitcoin in 2012 as a treemap: a rectangle of tiles for each directory"> | <img src="docs/terminal-petri.png" width="290" alt="Bitcoin in 2012 as a petri dish: a colony for each directory"> |
| **`skyline`** (the default). A building is a directory, a floor is a number of files, a lit window is a commit. | **`treemap`**. A tile is a file, in the colour of who touched it last. It turns grey when nobody does. | **`petri`**. Each directory is a colony. Those that change together drift together. |

All the options, and how to read each picture: [`docs/terminal.md`](docs/terminal.md).

### In the browser

`repolapse arcade REPO` makes a web page, `repolapse-arcade.html` in the current folder, and opens it (`-o` gives it
another name, `--no-open` only writes it). The page is one file, it works with no network, and it has two views:

| | |
|---|---|
| <img src="docs/arcade-authors.png" width="435" alt="Redis in 2015 as a mine: a shaft for each person, with crystals, ladders and words from the commit messages"> | <img src="docs/arcade-sediments.png" width="435" alt="Redis in 2015 as sediments: a block for each file, hot at the top and cold at the bottom"> |
| **Authors.** Time goes down and each shaft is a person: wide in busy days, closed in rock after a long pause. The words come from the commit messages. | **Sediments.** Each block is a file. The people fire their changes at it: what is changed goes to the top, white hot, and the rest sinks, cools and becomes a fossil. |

The gear button of the page changes the view, the length, the speed, the highlighted author and what is drawn, while you
watch. Options, keys and the panel: [`docs/arcade.md`](docs/arcade.md).

## Choose what to replay

These work in the terminal and in the browser:

```bash
repolapse --until 2012-03-29T00:00:00 go          # some of the dates: Go, up to Go 1.0
repolapse --only src/runtime --exclude testdata go  # some of the files
repolapse arcade --highlight "Ada Lovelace" my-repo # one author in colour, the others in grey
repolapse --duration 30 my-repo                   # the length, in seconds
repolapse arcade https://github.com/redis/redis   # a public repository, with no clone of your own
```

Dates, patterns, addresses and history files are explained in [`docs/histories.md`](docs/histories.md).

Some histories worth watching (each name is a local clone of that project):

```bash
repolapse vim                                       # Bram Moolenaar, then the community
repolapse cpython --until 2000-01-01T00:00:00       # Guido van Rossum in the 1990s
repolapse arcade sqlite --until 2010-01-01T00:00:00 # D. Richard Hipp's first decade
```

## Save it and share it

| To get | Give |
|---|---|
| a video (needs [`ffmpeg`](docs/terminal.md#save-a-video-a-gif-or-a-picture)) | `repolapse -o go.mp4 go` |
| an animated GIF | `repolapse -o go.gif go` |
| a picture of the end, or of a day | `repolapse -o go.png go`, and `--at 2012-01-05` for the day |
| a page with the two arcade views | `repolapse arcade -o go.html go` |
| the arcade as a picture, a video or a GIF (needs Chrome, Chromium or Edge, and `ffmpeg` for a video: see [`docs/arcade.md`](docs/arcade.md#save-a-picture-a-video-or-a-gif)) | `repolapse arcade -o go.png go`, `go.mp4` or `go.gif` |
| a small file with the history, to replay without Git | `repolapse export -o go.json.gz go` |

A history file takes the place of a repository in every command. It also plays in the
[web player](https://ctaverna.github.io/repolapse/play/), in the three styles of the terminal: the file stays on your
machine unless you put it online yourself.

**All of these hold names of authors and files, and most of them the subjects of commits.** To share a history without
them, make a file with `repolapse export --anonymize` and start from that.

## Commands

| Command | What it does |
|---|---|
| `repolapse [terminal] REPO` | plays the history in the terminal, or saves it with `-o` |
| `repolapse arcade REPO` | makes a web page that replays it as a pixel-art mine, or saves it with `-o` |
| `repolapse export REPO` | writes the history to a file |
| `repolapse stats REPO` | prints its numbers: commits, authors, files, first and last commit |
| `repolapse help [COMMAND]` | lists the commands, or the options of one (as `repolapse COMMAND -h`) |

`terminal` is what you get when the first word is not the name of a command. A folder with the name of a command is given
as a path: `repolapse ./terminal`.

| Document | What is in it |
|---|---|
| [`docs/terminal.md`](docs/terminal.md) | the three styles, all the options, pace and length, saving, plain text output |
| [`docs/arcade.md`](docs/arcade.md) | the two views, all the options, the panel, the address of the page |
| [`docs/histories.md`](docs/histories.md) | addresses, dates, patterns, numbers, history files |
| [`docs/web-player.md`](docs/web-player.md) | links to the web player, and how to put it in a page |
| [`docs/algorithms.md`](docs/algorithms.md) | how everything is computed |

## Good to know

- **It never reads file contents**, only commits and trees (`git log`, `git diff-tree`,
  `git ls-tree`). A blobless clone (`git clone --filter=blob:none`) is enough, and much smaller;
  repolapse does not make Git fetch anything from it.
- **Authors are counted as Git counts them**, like `git shortlog -sn`: someone who committed under
  two spellings appears twice, unless the repository has a `.mailmap`. The arcade also joins spellings that differ only by
  case, spaces or a middle initial.
- **The whole history is read before the replay starts**, and kept in memory. Go's, 69,000 commits,
  takes about five seconds on a laptop. For a history of millions of commits, replay a window with
  `--since` and `--until`.
- **The same history gives the same replay**, on every run and every system.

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
When a browser is found, `go test ./...` also saves a picture, a GIF and a video of a small history with it, which
takes about a minute; `REPOLAPSE_BROWSER` names the browser, and `REPOLAPSE_REAL_BROWSER=required` makes a missing
browser or ffmpeg a failure, as in the CI on Linux.

`go test ./internal/scene/skyline -run Golden -update` rewrites the golden frames after a change
you meant to make.

Bug reports and ideas are welcome as issues. How releases are made is in
[`docs/releasing.md`](docs/releasing.md).

## License

[MIT](LICENSE). The licences of the libraries and of the font that the binary holds are in
[`THIRD-PARTY-LICENSES.txt`](THIRD-PARTY-LICENSES.txt), which the release archives include.
