# Design: the panel of the arcade page

## What each setting costs

| Setting | What has to be done | Where |
|---|---|---|
| view, speed | nothing new | page |
| length | the seconds of each interval, and the keywords of the sediments (below) | page |
| highlight | the colours of the rock and of the crystals, the places on the walkway | page |
| panels, scenery | skip a drawing | page |

Nothing is asked of the program after the page is made.

## The length, and the keywords of the sediments

Of all the data, only two things depend on `--duration`: `seconds`, and the keywords of the sediments, chosen so that
there are about 1.7 for each second and never too many together. On redis they are 100 for 80 seconds and 240 for 300.
With the words of one length and the seconds of another they would crowd together, or almost vanish.

So the last part of `sedimentsKeywords`, from the sorted candidates to the ones that are kept, moves from Go to the page:

- Go writes all the candidates, in the order in which they are taken: interval, group, person, text, score.
- The page chooses among them, with the length on show, by the rules of today (budget, slots, same shaft, same text).
- The scores are already rounded to whole units, so the order does not depend on the platform. The times are sums and
  products of doubles, which are the same in Go (with the explicit conversions) and in JavaScript.

The candidates were counted on the 16 histories of the gallery: from 231 to 1,749, that is from 2 to 17 KB in gzip. The
rules are in one place only: the Go code that chose is removed, and its tests move to Node. Before removing it, its choices
for three histories and three lengths are saved as the expected values of the new tests.

`auto` for the page: Go also writes the automatic length, `autoSeconds`, for pages made with a number.

## The highlight

In Go the highlight changes the shafts when there are more than 13 people, because that person is placed first. To do it in
the page would need the commits of every person in every interval and a second copy of the placing in JavaScript.

The page changes the colours only, for people who have a shaft. In the gallery these are from 17 to 98, and hold from 70% to
99% of the commits in 13 histories out of 16, 50% in two and 22% in the largest. What is lost: a short burst of work of that
person may be in the shaft of the other authors. `--highlight` remains the way to have it all.

Two alternatives were left out: a second set of shafts for each person (from 8 to 38 KB each, dozens of them), and the program
compiled to WebAssembly in the page (1.5 MB, plus the whole history).

The mine draws its colours in the rock, so a new highlight drops the chunks and the section and makes them again. The
simulation of the sediments is made again and brought to the same interval, as for a jump.

## Drawing the parts

- `drawAuthorsText` and `drawSedimentsText` ask `page.parts` before each piece. The names in the whole section
  follow `names` and `words`, as in the mine.
- Particles are still simulated, since they take numbers from the seeded generator; only their drawing is skipped (R4.4).
- With `lights` off the page uses `drawPlain`. A canvas that has a WebGL context cannot give a 2D one, so the
  plain picture goes on a canvas of its own, and the page shows one or the other.

## The settings in one place

`settings.js`, a new script loaded after `base.js`, with no use of the document, so that Node tests it:

- `defaultsOf(data, app)`: the values the page was made with.
- `readSettings(hash, defaults, data)`: the settings of an address, each checked on its own.
- `writeSettings(settings, defaults)`: the part after `#`, with what differs from the defaults.

`Page.apply(settings)` compares with the settings on show and does only what is needed. The panel, the buttons of the bar,
the address and `hashchange` all go through it. `history.replaceState` does not fire `hashchange`, so there is no loop; it is
called inside a `try`, since browsers limit how often it is used and some may refuse it on pages opened from
disk.

## The panel

Plain HTML in `index.html`, inside `#app` so that it is there in full screen: radio buttons for the view and the speed, two
`<select>`, check boxes for the parts. It has the colours of the page, light and dark. The names of the authors are added with
`textContent`.

## In Go

- `cmd/repolapse/arcade.go`: `--hud` and `--scenery`, read with `scene.ParseList`, which the replay uses already.
- `arcade.Data`: `autoSeconds`, the names of the parts that are off (`hidden`), the candidates in place of the chosen words.
- `internal/arcade` holds the names of the parts, `PanelNames` and `SceneryNames`; the page has the same lists, and a test
  compares them.

`header` and `ticker` have the names of the terminal because they are the same thing. `board`, `calendar` and `summary` have
no counterpart in the arcade.
