# The web player

A page that plays a [history file](history-format.md) in the browser, with the same picture as the
terminal. The program (`cmd/repolapse-web`) is compiled to WebAssembly and does all the work; the
page loads the file, asks for the picture of each step and paints it on a canvas. There is no
server: the page is static files, and a file you open from your disk is never uploaded.

## Using it

Open the player and choose a file, drop one on the page, or put an address in the link:

```
https://ctaverna.github.io/repolapse/play/?src=ADDRESS
```

`ADDRESS` is the `https://` address of a history file (plain or `.gz`), or a path on the same site.
The site that holds the file must let other pages read it. `raw.githubusercontent.com` does, so a
file in a public GitHub repository works.

| In the link | Meaning | Default |
|---|---|---|
| `src` | the file to load | none: the page asks for one |
| `duration` | length of the replay: a number of seconds (0.1 to 600), or `auto` to take it from the history (see below). Any other value is ignored | `auto` (60 with `t`) |
| `pace` | how screen time is shared among the commits: `commits`, `time` or `auto`, as `--pace` takes it (see below). An unknown value is ignored, and the player says so | `auto` (`commits` with `t`) |
| `fps` | frames per second (1 to 60) | 24 |
| `scenery` | what is drawn besides the data: `all`, `none`, or a list of the style's own, as `--scenery` takes it (see [`terminal.md`](terminal.md#options)) | all |
| `hud` | which panels, the same for every style: `all`, `none`, or a list of `header`, `board`, `calendar`, `ticker`, `summary` | header,board,calendar,ticker |
| `exclude` | leave out files, as `--exclude` does: a comma-separated list of patterns (see below) | none |
| `only` | replay only these files or folders, as `--only` does: a comma-separated list of patterns | none |
| `highlight` | draw this author in their colour and every other author in grey, as `--highlight` does | none |
| `style` | the way to show the history: `skyline`, `treemap` or `petri` | skyline |
| `t` | start at this many seconds | 0 |
| `loop=1` | start again at the end | off |
| `embed=1` | only the picture and a play button (below) | off |
| `font=N` | the font size, in pixels, to start from (8 to 40): a smaller font gives more cells and a sharper picture | 16 |
| `controls=1` | with `embed=1`: the whole bar (play, start, position, time, full screen) instead of the play button only | off |
| `options=1` | with `embed=1`: also the button of the panel of choices | off |

## Pace and length

`pace` and `duration` are applied by the same code as `--pace` and `--duration` of the command line
(see [Pace and length](terminal.md#pace-and-length)). With `commits` every commit gets the same screen time, with
`time` screen time follows the dates (a long silence is cut short), and `auto` picks one of the two
for the history. `duration=auto` takes the length from the history, between 10 and 120 seconds. Both
are worked out on the history that is left after the filters. The held last picture is not counted
in the length.

- **Links with `t`.** The start `t` is in seconds from the start of the replay, so it names the
  same moment only if the length and the pace are the ones the link was written with. A link
  written before `auto` existed played 60 seconds, with the pace by commit. So a link with `t` and
  no valid `duration` plays 60 seconds, and a link with `t` and no valid `pace` plays by commit,
  each on its own, whether or not the link has the other. A `duration` or a `pace` in the link always
  wins. A link without `t` gets `auto` for both.
- **What is on show.** The time in the bar has a tooltip, and a text for screen readers, that
  gives the length and the pace and says which of them came from `auto`, for example
  `Length 49 seconds, chosen automatically. Pace by date, chosen automatically.` The panel has
  the same in one line. The box of messages at the top is not used for this: it is for what was
  left out.

## Filters and highlight

`exclude` and `only` take the patterns of the command line ([`histories.md`](histories.md#some-of-the-files) has the syntax: `vendor`,
`*.pb.go`, `src/gen`, `**/testdata`), and `highlight` the whole name of an author, in any case, as
it is in the history file:

```
.../play/?src=ADDRESS&only=src/cmd&exclude=*_test.go&highlight=Ada%20Lovelace
```

- A list is split on commas, so a comma cannot be part of a pattern in a link. Write spaces, letters
  outside ASCII and other special characters percent-encoded (`%20`, `%C3%A7`); a `+` in a link is a
  space, so write a plus as `%2B`.
- The limits are 20 patterns, 100 characters for a pattern and 100 for the name. A parameter over a
  limit is ignored and the player says so.
- The filters are applied once, when the file is loaded, by the same code as the command line: the
  city is laid out on the files that are kept, and a commit that changes none of them is left out.
  The highlight is applied without loading the file again, to the history that is left after the
  filters, so a name that has no commit left is unknown.
- When a filter selects no file or no commit, or a pattern is not valid, or the name is not an
  author, the player shows a short message at the top and plays without that setting, keeping the
  others. When a filter fails, the name is looked up in the whole history. The message can be closed.
- Patterns, names and messages are only ever shown as text. They are not written back into the
  address, and they cannot run script, load a file or change the page.

## Choosing what to show

The gear button opens a panel of small switches, of the same size for every style. On top, the
panels, the same for every style: header, authors, calendar, ticker and the summary at the end.
Then the pace and length (below), then the style: skyline, treemap or petri; choosing another one keeps the panels and the place in
the replay, and turns on all the scenery of the new style. At the bottom, the scenery of the
style on show (for the city trees, weather and traffic). A switch takes effect at once, the replay goes on from where it is,
and the address changes to say what differs from the default, so the link can be shared. The
panel is made from what the program says can be switched for the style. Inside a frame (`embed=1`) it is offered only with `options=1` (see below).

**Pace and length.** The pace has three choices: By commit, By date and Automatic. The length is a
list: Automatic, 15, 30, 60, 120 and 300 seconds, with the number of the link added when it is
another one. Under them one line says what is on show, for example
`49 s, by date (both chosen automatically)`. A choice is applied at once, without reading the
history file again, as the switches are, and the place in the replay is kept as a share of its
length. Each choice is written into the address, also when it is the default (`pace=auto`,
`duration=auto`), so that a `t` left in the address cannot be read as 60 seconds or as the pace by
commit.

Keys: space plays and pauses, left and right move one second, `Home` goes to the start, `f` is
full screen. A click or a tap on the picture plays and pauses. When the system asks for reduced
motion the page does not start by itself: it shows the last picture, with the summary when `hud`
has it, and a play button.

## In another page

```html
<iframe src="https://ctaverna.github.io/repolapse/play/?embed=1&src=ADDRESS" width="800" height="500"></iframe>
```

When the replay ends, the player sends the page that holds it `{type: "repolapse-ended", name: NAME}`
with `postMessage`, so that the page can go on to the next one.

With `options=1` the frame also shows the gear button. The address that changes is the frame's, which
the visitor does not see, so each change is also sent to the page that holds it:
`{type: "repolapse-options", scenery: LIST, hud: LIST, style: NAME, pace: PACE, duration: LENGTH}`, with an empty value for one that is not in the address. The
page can put them in the address of the next replay it loads, so the choices carry over.

## What it will and will not do

- It asks for nothing but its own files and the file you name. It sets no cookie and stores nothing.
  It has a Content Security Policy that allows scripts only from its own site.
- It counts how it is used, on the published site only (`ctaverna.github.io`), and not at all when
  the browser sends "Do Not Track" or Global Privacy Control. Two small messages go to Google
  Analytics: one when a replay starts and one when the page is left. They say the style on show,
  whether the player is in a frame and whether the file came from a link; the seconds the replay
  was playing, whether it reached the end, and how many times the visitor moved in it, used full
  screen or changed a switch. They never hold the address or the name of the file, anything from
  inside it, the address of the page or the referrer. The number that ties the two messages is
  random, made when the page opens and forgotten when it closes. The code is `web/stats.js`.
- Text from a file (names, subjects) is painted on the canvas or set as text, never as HTML.
- A file larger than 64 MB once unpacked is refused, as in the terminal.
- It cannot clone a repository: browsers cannot reach Git hosts. Make the file with
  `repolapse export`, which can, then open it.

## Numbers

Measured with Go's history, 69,615 commits, a file of 4.5 MB compressed, on a laptop: the program
for the browser is 1.4 MB compressed; the file loads and the first picture is on the screen in
about 1.5 seconds; each picture takes about half a millisecond; jumping to the end, or back to the
start, takes about a second.

## Building and testing

```bash
scripts/build-web.sh dist-web            # the page, repolapse.wasm and wasm_exec.js in dist-web/
node --test web/test/*.test.mjs          # the painter, the rules, the page's files
node web/test/e2e.mjs dist-web small.json.gz [big.json.gz]   # in a real browser
```

`e2e.mjs` needs Node 22 or later and Chrome or Chromium (set `CHROME` to point at it; set `SHOTS` to
a folder to keep screenshots). Without a browser it says so and passes. Serve `dist-web/` from any
static server, bound to `127.0.0.1`, to try it by hand.

How it is made: [`internal/replay`](../internal/replay) decides what picture belongs to which step,
for the terminal and the web alike; [`internal/webapi`](../internal/webapi) is the small surface
the page calls; [`web/painter.js`](../web/painter.js) draws block and line characters as
rectangles, so that cells meet exactly in any font.
