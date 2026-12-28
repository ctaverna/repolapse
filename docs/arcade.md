# The arcade

`repolapse arcade REPO` makes a web page that replays the history as a pixel-art mine, and opens it
in your browser. Time goes down. There are two views, and the page has both:

- **Authors.** Each shaft is a person. A shaft is wide when there are many commits in those days,
  and closed in solid rock after a long pause. The crystals in the walls are the changes, in the
  colour of the type of file, and words from the commit messages show what the work was about.
- **Sediments.** Each block is a file, in the shaft of its folders. The people stand on a walkway
  and fire the changes with cannons. A block that is changed goes to the top, white hot. The others
  sink, cool and become fossils.

<img src="arcade-authors.png" width="480" alt="Redis in 2015 as a mine: a shaft for each person, with crystals, ladders and words from the commit messages">
<img src="arcade-sediments.png" width="480" alt="Redis in 2015 as sediments: a block for each file, hot at the top and cold at the bottom">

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

## Options

| Option | Default | What it does |
|---|---|---|
| `-o FILE` | | write the page to `FILE` (`.html` or `.htm`, in any case) and do not open it. A video, a GIF or a picture is made by `repolapse terminal -o` |
| `--style authors\|sediments` | `authors` | the view on show first |
| `--duration SECONDS` | `auto` | the length at speed 1x, from 10 to 600 seconds, the same for both views. `auto` is about 8 intervals a second, at most half a second for each commit |
| `--highlight NAME` | | keep one author in colour and turn the others grey, in both views. The whole name, in any case, as in the history; an unknown name is an error, as in the replay |
| `--hud LIST` | `all` | the panels the page draws at the start: `all`, `none`, or a list of `header`, `names`, `words`, `legend`, `ticker`, `map`. The page can turn each on or off |
| `--scenery LIST` | `all` | what the page draws besides the data at the start: `all`, `none`, or a list of `lights`, `particles` |
| `--since`, `--until`, `--only`, `--exclude`, `--clone-timeout` | | as in the replay (see [`histories.md`](histories.md)) |

`--hud` and `--scenery` take lists as in the replay, and a name that only the terminal has (such as
`board`) is an unknown name. There are no `--pace`, `--fps`, `--color` and `--plain`: in the arcade the depth
is the calendar.

## In the page

Space plays and pauses, left and right move by one second, `Home` goes to the start
and `f` is full screen. The magnifier button in the bar switches the camera between the replay and a full
overview of the section, and back. Point at a shaft, a pause or a block to see what it is. The page works in the
current Chrome, Edge, Firefox and Safari. Without WebGL 2 it shows the same picture with no light
effects. The picture takes the height of the window that is left under the bar and the text, down to
480 pixels wide; below that the page scrolls. How it is computed is in [`docs/algorithms.md`](algorithms.md).

## The panel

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

## In a frame

The page can be shown in an `iframe` of another page. With `?embed=1` in its address the bar leaves out the
view switcher, which the page around it usually has no use for; the view selector of the panel stays. Fullscreen
in a frame needs `allow="fullscreen"` on the `iframe`. When the page is framed it sends two messages to
`window.parent` with `postMessage`:

- `repolapse-options`, when a setting changes: the choices as the address words them (`style`, `duration`, `speed`, `highlight`, `hud`, `scenery`) and `hash`, the address fragment that holds them.
- `repolapse-ended`, once, when the show reaches its end, with the `name` of the repository.

```html
<iframe src="arcade.html?embed=1" width="900" height="560" allow="fullscreen"></iframe>
```

## The address

The address keeps the choices, so a link opens the page as you left it. After `#`, with `&` between them:
`style=authors|sediments`, `duration=auto` or 10 to 600, `speed=0.5|1|2|4`, `highlight=NAME` (any case; empty for
nobody), `hud=LIST`, `scenery=LIST`, and `t=SECONDS` to start at that second, paused. A value of any other kind is
ignored. A setting that is the default of the page is not written, a choice does not add an entry to the history
of the browser, and the first choice removes `t`.
