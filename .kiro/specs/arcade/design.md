# Design: arcade

## Data flow

```
source.Open ─► history ─► arcade.Build ─► Data ─► arcade.WritePage ─► one HTML file ─► browser
 (window, filters)          intervals       (plain       (template, scripts,
                            people           values)      font, data in gzip)
                            authors view
                            sediments view
                            keywords
```

Go decides everything that needs the history: who has a shaft and when, which files are
blocks, the keywords, the length. The page draws, and simulates the shots and the falling blocks.

## Where the code goes

- `internal/arcade` (new), pure functions of a history:
  - `intervals.go`: cutting, the interval of each commit, the length.
  - `people.go`: joining the spellings, ranking, the highlight.
  - `authors.go`: shafts, pauses, tunnels, crystals. `filetype.go`: the five types.
  - `sediments.go`: groups (`plan.Build` with 14 groups), sampling, the changes of each interval.
  - `keywords.go`, with `stopwords_en.txt` and `stopwords_it.txt`.
  - `page.go`: the HTML file. `page/`: `index.html`, `style.css`, the font and the scripts, embedded.
- `cmd/repolapse/arcade.go` (new): flags, output file, messages. `browser.go`: starts the browser.
- The temporary file, the shared groups of options and the table of commands are those of
  `.kiro/specs/command-tree/`.

Only `cmd/repolapse` imports `internal/arcade`. The test that keeps the font out of
`cmd/repolapse-web` checks this package too.

### Scripts

Classic scripts, put in the page one after the other in this order, with no bundler:

| File | What it holds |
|---|---|
| `base.js` | constants, noise, palettes, sprites, the seeded generator |
| `authors.js` | the mine: rock, shafts, section |
| `sediments.js` | the simulation of blocks, people and cannons, then its drawing |
| `light.js` | WebGL 2: lights, bloom, fog; the plain copy without it |
| `main.js` | the loop, the controls, the text, the pointer |

`base.js` and the simulation do not touch the document, so Node loads them with `vm` in the tests.

## Intervals and length

`n = clamp(round(120 × commits^0.2), 240, 660)`; `size = max(60, ceil(span / n))` seconds, where the span
is from the first committer time to the largest one, computed in unsigned arithmetic so that it cannot
overflow. The interval of a commit is `(time - first) / size`, and never less than that of the commit
before. The power is written with the explicit conversions of `replay.AutoSeconds`, for R8.1.

| History | Commits | Intervals | Arcade `auto` | Terminal `auto` |
|---|---|---|---|---|
| a small project | 73 | 283 | 34 s | 16 s |
| peps 2016-2020 | 2,592 | 578 | 70 s | 53 s |
| bitcoin 2009-2012 | 3,468 | 613 | 74 s | 49 s |
| redis 2009-2021 | 10,791 | 660 | 80 s | 79 s |
| sqlite | 33,535 | 660 | 80 s | 110 s |

One commit with a wrong date far in the future pushes the rest into the last interval. It is accepted,
as `--until` can cut it.

In the sediments an interval with changes weighs `1 + 0.3 × log2(1 + changes/2)`, one with commits but no
change 0.5, and an empty one the same small share for all, within the 30% of R3.5.

## Authors

- A stretch of work of one person is a span, closed after a silence of `max(14, intervals/22)`
  intervals. Spans are placed from the largest, by commits and length, in the first free lane from the
  centre, with 5 intervals between two spans; a person goes back to their first lane if it is free. With
  13 people or fewer each has a lane for the whole history. The highlighted person is placed first in
  the lanes left free by the others or, when there is none, takes the place of the smallest spans in the
  way.
- The width is `ladder + c × sqrt(commits nearby)`, with one `c` for the whole picture, the largest that fits.
- Rock, digs and lights are drawn in chunks of 256 rows, made a few rows a frame, before they are needed.

## Sediments

- Sampling: `each = ceil(peak files / 2600)`; a path is kept when its hash (FNV-1a, 32 bits) is a multiple of
  `each`, so the choice does not depend on the order.
- Layout: a search for the largest block, from 24 down to 3 pixels, for which every shaft fits in the
  width. It runs when a shaft opens, closes or overflows, and at most every 4.5 seconds otherwise, so that
  the stacks do not move all the time.
- People: a position to reach (over the home folder, 40 pixels from the next person), at most 110 pixels
  a second at rest. The home changes when another folder has 1.5 times its recent work, which halves in
  about 10 intervals.
- Cannons: a queue for each person, grouped by folder; the barrel turns to the nearest folder in its
  sense of rotation. The rate grows with the queue and the delay. Past 2 seconds of delay the
  history goes at 0.35 of its speed (R5.6).
- The person stands behind the barrel, on the side away from the target.

## Keywords

A subject is cleaned (addresses, numbers of issues, merges, reverts), its prefix (`area:`, `fix(area):`)
counts more, and the rest gives words and pairs. For each author and stretch of work a word scores
`weight^0.8 × (ln(commits / commits with the word) + 0.6)`, less if it is in one commit only or was used just
before. The best are kept within the limits of R4.5 and, for the sediments, about 1.7 for each second.

## Same show every time

The loop adds the time of each frame, times the speed, to a debt and makes whole steps of 1/60 until it
is paid; the drawing shows the last step. After a stall it pays at most 8 steps a frame, so the replay
goes on from where it was (R8.3). Particles use the seeded generator, reset at the start and after each
jump. The ambient effects (dust, fog, sparkle) use the number of steps as their time.

The speed multiplies the steps, so at 4x everything is faster, people included. The prototype kept the people
slower than the history; it cannot give the same show at each speed.

For phase 6, a program that drives the page can make the steps of a frame, draw, and take the
picture, at its own pace.

## Safety of the page

- The data is JSON in gzip in base64, in a script element that is not run, so no name can close an
  element. The title goes through `html/template`. The page writes text with `textContent` and on the
  canvas only.
- The policy: `default-src 'none'`, the hashes of the one script and the one style, `font-src data:`. There
  is no `connect-src` and no `img-src`.
- Control characters and the marks that change the direction of the text are removed from names and
  subjects, as the terminal does.
- The gzip has no time and no name in its header, for R8.1. Its bytes depend on the version of Go, as
  does the program.

## Font

Jersey 15 (SIL Open Font License), in the subsets latin and latin-ext: 10 KB in WOFF2. Characters it does not
have are drawn with the fonts of the system, by the browser. The licence goes in `THIRD-PARTY-LICENSES.txt`
through its script, and in a comment of the page.

## What a prototype measured

- Data of the two views, in gzip: from 37 KB to 388 KB for the 16 histories of the gallery. Scripts: 68 KB.
- The data of the sediments for sqlite (33,535 commits) is made in 0.25 seconds, reading of the file included.
- In Chrome, from the start to the end of redis, with 1,340 blocks: 60 frames a second, longest frame 17
  ms, 81 seconds for a length of 80, every block in its shaft.
- Not measured by the prototype: Firefox, Safari, histories with 2,600 blocks and many changes in each interval.

## What the program measured

The prototype figures above are the first ones. These are those of the program, on a recent laptop, with the
16 histories of the gallery. The figures are of Chrome. Firefox and Safari were tried by hand and work
well, with no measure taken.

- The page: from 212 KB (free-programming-books) to 637 KB (react 2019-2021), all under 1 MB. The data is from
  26 KB to 344 KB in gzip, the scripts 160 KB, the font 10 KB.
- The page is made in less than 1 second after the history is read, from 31 ms (progit2) to 918 ms (sqlite);
  reading takes from 8 to 90 ms. The data of the two views and the keywords for sqlite take 0.87 seconds, the
  page 46 ms. This is within R9.3.
- From the start to the end, at 1920x1080: 58.5 to 60 frames a second, on redis, sqlite, kubernetes, react and
  cpython, in both views. These are within R9.3 on average.
- What is slower than R9.3 asks:
  - In the authors view a frame can take 170 to 270 ms when a chunk of 256 rows of rock has to be made at
    once: when the page starts, after a jump to a place, and now and then when the dig goes down faster than
    the chunks are made ahead. The mean is 58.5 frames a second, with a few such frames in a show.
  - The first picture of the sediments takes 70 ms, as the cave behind the shafts is drawn once.
  - Without WebGL 2 there are no light effects, and the picture is drawn at 960x540.
- A jump in the sediments goes from the start and replays every interval: 23 ms to the end of sqlite (2,329 blocks), as measured by the page itself.

## Alternatives

- Drawing in Go and playing in a terminal: the light and the resolution are the point of this mode.
- A name for the technique (`pixelart`) or for the place (`browser`) in place of `arcade`: the first would not
  hold views of another kind, such as 3D; the second does not say what one will see.
- A window made by the program: a graphics library for three systems, with cgo, against one static binary.
- A small server on the machine: a process to keep alive and to stop, for a page that needs nothing from it.
- WebAssembly, as the web player: 60 frames a second of drawing are simpler and lighter in JavaScript, and
  the program has already done the part that needs Go.
- The pace and the length of the terminal: they share the time among the commits; here the depth is the
  calendar.
