# Design: saving the arcade

## Data flow

```
source.Open ─► arcade.BuildWith ─► arcade.WritePage ─► private temporary folder
                                                             │ file://
                       internal/browser  ◄── pipes ──►  Chrome, no window
                             │                          arcade.capture.frame(steps)
                             │ JPEG or PNG
                       image.RGBA ─► frameSink (mp4, gif, png: those of the terminal)
```

## Who records

The program drives a browser. The page could record itself with `MediaRecorder` or `VideoEncoder`, but:

- `MediaRecorder` follows the clock: a slow machine loses frames.
- `VideoEncoder` gives H.264 packets with no MP4 around them, and is not the same in every browser. The page would carry a
  writer of MP4 and one of GIF, which the program has already.
- `repolapse arcade -o` has to end with a file in the right place, with no click and no download folder.

A Go library to drive Chrome would be a large dependency for the few commands used here.

## Measures

Taken with Chrome 159 on an Apple silicon laptop, with the history of Redis from the gallery, 1920x1080 if not said otherwise.

| What | Authors | Sediments |
|---|---|---|
| two steps and a drawing | 8 ms | 9 ms |
| frame as JPEG, quality 100 (4:4:4), 2 MB | 117 ms | 103 ms |
| frame as JPEG, quality 95 (4:2:0), 0.6 MB | 52 ms | 40 ms |
| frame as PNG, 3.3 MB | 177 ms | 170 ms |
| `Page.captureScreenshot`, PNG | 401 ms | 455 ms |
| whole MP4, for each frame | 110 ms | 92 ms |
| whole MP4 at 1280x720, for each frame | 60 ms | 52 ms |
| weight of an MP4, each second at 30 frames | 1.2 MB | 0.7 MB |
| the same at 1280x720 | 0.55 MB | 0.45 MB |
| weight of a GIF, 640x360, each second at 10 frames | 1.6 MB | 1.2 MB |
| the same with `lights` off | 1.6 MB | 0.3 MB |
| the same at 480x270, with lights | 0.9 MB | 0.7 MB |
| the same at 512x288, 10 frames | 1.0 MB | 0.8 MB |
| the same at 512x288, 8 frames | 0.8 MB | 0.6 MB |
| the same at 576x324, 8 frames | 1.0 MB | 0.8 MB |

The rows at 1280x720 and those of the GIF were taken with two runs at a time, so alone they are no slower.

- The show with the automatic length lasts from 76 to 89 seconds on three histories. That is about 2,600 frames: about 3
  minutes. With `-crf 20` the two views of redis weigh 115 and 61 MB; `-crf 23` takes about 30% off, with no loss that can be
  seen, and is the one used. At 1280x720 it would be half of both, but the art pixels of 960x540 are no longer a whole
  number of pixels, and the picture is less sharp.
- A GIF of 15 seconds, with title and end, is from 20 to 23 seconds: from 15 to 23 MB at 576x324 and 8 frames. At 640x360
  and 10 frames it would be about half as much again. At 512x288 it would be from 13 to 16 MB, but the text has a smallest size, and there the lower row of the
  names of the folders touches the bar at the foot.
- Drawing with the processor (SwiftShader) takes about 5 times as long.
- Twelve pictures, one for each second, were the same in two runs, picture and text, on the graphics card and with
  SwiftShader, once the loop of the page was stopped. With the loop running, they differed.

## In the page

A small script, `capture.js`, after `main.js`, with the entry `window.arcade.capture`:

- `begin(width, height)`: stops the loop for good, so that only the steps asked for are made; forgets the pointer; puts the
  view at its start, playing, whatever the setting of reduced motion; makes a canvas of the size of the file. Gives whether
  there is WebGL 2, and whether a processor does its work.
- `frame(steps, type)`: makes the steps, draws, puts picture and text on the canvas and gives it as base64. It also says
  whether the show has ended (`view.finished`).
- `goTo(position)`: for one picture. Seeks 3 seconds of the show before the position, plays and makes steps with no
  drawing until it is reached. With no position it goes on to the end of the show.

What this asks of the code that exists:

- `startLoop` checks a flag of the page and no longer asks for a frame.
- `drawText` and `render` take the width of the stage from one method of the page, which during a capture gives the
  width of the file with a pixel ratio of 1. The picture of WebGL is from 960 to 1920 wide in the window; in a capture it is
  from 960 to the width of the file, and is made smaller with smoothing for a GIF.
- Text is drawn once a frame: some of it moves a little at each drawing (the names on the walkway, the words that fall),
  so its picture depends on the rate, not on the machine. The state of the simulation does not.

`play` is never called after the last interval, since it would start the show again: `finished` ends the capture. After
it, the last picture is given to the encoder again for 2 seconds, and is not drawn.

## `internal/browser` (new)

Only what is needed of the DevTools protocol: `Find`, `Start`, `Open(page)`, `Eval`, `Close`.

- **Pipes.** `--remote-debugging-pipe`: JSON messages ended by a zero byte, on descriptors 3 and 4. With a port, any
  program on the machine, of any user, could drive a browser that reads the files of this user; and it would need a
  WebSocket client. Tried in Go on macOS with `ExtraFiles`: 0.6 seconds from the start to the page ready, 70 ms a frame.
  On Windows `ExtraFiles` does not exist: the handles are passed with `SysProcAttr.AdditionalInheritedHandles` and
  `--remote-debugging-io-pipes`. **This has not been tried**: it is the first thing of task 1. If it does not work, stop and
  decide; a port only on Windows would change R5.4.
- **Command line.** `--headless=new`, a new `--user-data-dir`, no first run, no background requests, no extensions, no sync.
  Never `--no-sandbox`. Drawing with the processor needs `--enable-unsafe-swiftshader`; the only page it opens is ours.
- **Processes.** A group of its own, and the end of the whole group, as `internal/out/mp4` does. The three `proc_*.go` files
  move to a package that both use. The end is asked with `Browser.close`, then forced after 3 seconds. The folder is removed
  after the browser has gone, trying again for a while on Windows, where files stay in use.
- **Limits.** One message is at most 64 MB. An answer is awaited for 60 seconds, or until the context ends. Messages with
  no request, or for another request, are skipped.
- **Where it looks.** macOS: `/Applications` and the one of the user. Windows: Program Files and the local data of the
  user. Linux: the names in `PATH`. Chromium installed with snap has a `/tmp` of its own and may not see the page: the
  message for a page that does not open names `--browser`.

## In the command

- `cmd/repolapse/arcade_save.go`: checks, page, browser, loop over the frames. It uses `frameSink`, `tempfile.go`,
  `progress.go` and the messages about ffmpeg of `save.go`.
- The order: options, browser, ffmpeg, temporary file, history, page, browser started, frames.
- Frame `n` comes after `round(60n/fps) - round(60(n-1)/fps)` steps, the rule of the delays of a GIF.
- JPEG at quality 100 for the MP4, which loses colour in H.264 anyway; PNG for a GIF and a picture. JPEG and PNG are decoded with
  the standard library, the next frame being drawn meanwhile: at most two frames are in memory.
- A page made for a file has `--duration` and the parts in its data, as the one of `-o FILE.html`. No setting
  goes through the address.
- `appliesTo`, the table of the options that do not apply, is of the terminal: it becomes a field of `flagSet`, with a table
  for each command, so that the help of `arcade` says it too.
- The day of `--at` becomes a position with `First` and `Size` of the data.

## Alternatives

- `Page.captureScreenshot` for each frame: four times slower, and the page would have to be laid out for it.
- WebP without loss from the page: 300 ms a frame.
- Raw pixels: 11 MB of base64 a frame, about 230 ms.
- Drawing the arcade in Go: a second copy of 4,000 lines of JavaScript and of the shaders.
- An environment variable for the browser: an option is in the help, and in the message of the error.
