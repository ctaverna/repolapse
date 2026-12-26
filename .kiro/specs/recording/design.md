# Design: recording

## Data flow

```
source.Open ─► history ─► Pacing.Resolve ─► replay.Replay ─► Grid(1..Steps)
                                                               │
                                                     raster.Painter.Paint
                                                     (picture, changed rectangle)
                                                        │              │
                                                   out/mp4          out/gif
                                               ffmpeg's stdin     own writer
```

`replay.Replay` is what the web player uses, so the frames are the same (R1.4).

## Where the code goes

- `internal/raster` (new): `Painter`, which turns a `cell.Grid` into an `image.RGBA`; the table of
  drawn symbols; the fonts; `Layout(width, height)`, which gives the cells and margins of R2.
- `internal/out/gif` (new): the streaming writer and the reduction of colours.
- `internal/out/mp4` (new): finding, checking and running ffmpeg.
- `cmd/repolapse/record.go` (new): flags, temporary file, progress, messages.

Only `cmd/repolapse` imports `internal/raster`, so the font stays out of the web build. A test checks the
imports of `cmd/repolapse-web`.

## Painter

The painter keeps the cells of the last frame and repaints only those that differ. It returns the
rectangle that covers them, which the GIF writer uses.

- Drawn symbols: the table of `web/painter.js`, in fractions of the cell, rounded to whole pixels in
  the same way. `▶` is added as a filled triangle, in Go only: the web draws it with the font of the
  browser. A test reads the code points of the JavaScript table and compares the two, so they
  cannot drift apart.
- Other characters: masks made once per character and width, blended in the colour of the text.
  The font size is 5/6 of the height of the cell: Go Mono is 0.6 of its size wide, so a
  character is exactly half a cell height wide (at 1080p: 20 pixels, 12x24 cells).
- A glyph from `--font` that is wider than its cells is scaled down to fit. The first font of a
  collection is used.
- `golang.org/x/image` is documented as not safe for hostile fonts in every case, so errors and panics
  of loading a glyph of `--font` give the empty box.

## GIF

The standard library can only encode a whole animation held in memory (over 300 MB for a replay
of 78 seconds at 800x448), so the package writes the container itself: header, loop
extension, and for each frame a control block, a local palette and the data from `compress/lzw`.

Reduction of colours, for one frame: count the changed pixels of each colour; start from one box; split the box
with the largest weighted error along the axis where the error is, at its mean; stop at 255
boxes; each box becomes its weighted mean. The colours are sorted first, so the result does not
depend on the order of a map (R1.5). Frames of the sample histories have up to 5,000 colours.

The frame before is compared by its original colours, not the reduced ones: a pixel that did not
change is transparent and keeps what it shows (R5.3).

The writer holds back one frame, to know its delay before writing it. The delay of frame `i` is
`round(100·i/fps) - round(100·(i-1)/fps)`.

## MP4

```
ffmpeg -hide_banner -loglevel error -y -f rawvideo -pix_fmt rgba -s WxH -r FPS -i -
       -vf scale=out_color_matrix=bt709:out_range=tv -c:v libx264 -crf 20 -pix_fmt yuv420p
       -colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv
       -movflags +faststart -f mp4 file:TEMP
```

- `file:` and `-f mp4` keep a name from being read as an option or a protocol.
- The arguments are a list, with no shell. `exec.LookPath` does not take a program from the current folder.
- The encoder is checked with `ffmpeg -hide_banner -encoders`.
- On Ctrl+C the context kills ffmpeg, the program waits for it, then removes the temporary file.
- The last 4 KB of its standard error are kept for R4.4, with control characters removed.

## What a prototype measured

One machine, release-like build. Lengths include a hold of 12 seconds.

| File | Size | Length | Weight | Time |
|---|---|---|---|---|
| cpython 1990-2000, skyline, MP4 | 1920x1080 | 90 s | 27.5 MB | 8 s |
| progit2, treemap, MP4 | 1920x1080 | 73 s | 6.2 MB | 8 s |
| progit2, petri, MP4 | 1920x1080 | 73 s | 5.9 MB | 12 s |
| cpython, skyline, GIF at 12 fps | 800x448 | 42 s | 9.6 MB | 3 s |
| kubernetes 2014-2015, petri, GIF at 12 fps | 800x448 | 42 s | 6.5 MB | 3 s |

- Drawing took 1.2 of the 8 seconds of the first row; the rest is mostly ffmpeg.
- After decoding, the MP4 differed from the frame drawn by 1.2 levels of 255 on average.
- A test program with the painter, the font and the GIF code was 0.7 MB larger than `repolapse`.
- Built-in font: of 17 sample histories, 11 have at least one author name or subject with
  characters it does not have, almost all Chinese, Japanese, Korean or Arabic, and emoji. Western Latin
  was covered in all of them; Vietnamese is only in part. Two system fonts, tried by hand as `--font`, had the Chinese characters.

## Alternatives

- Recording a terminal with VHS: three external programs, and less control of the size and the frames.
- A font for every script inside the program: many megabytes for a rare need.
- Fonts of the system by themselves: different pixels on each machine (R1.5).
- Asciicast: mostly a step towards a GIF, which the program now writes itself.
