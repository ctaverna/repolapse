# Requirements: the web player

Scope: a static web page that plays a history file in the browser, with the same picture the
terminal shows. The program of `internal/...` is compiled to WebAssembly and does all the work; the
page only loads the file, asks for pictures and paints them. It reads the files described in
`docs/history-format.md` and is what the
[gallery](https://ctaverna.github.io/projects/repolapse/gallery/) links to.

Out of scope: the gallery pages and their checks, cloning a repository in the browser (browsers
cannot reach Git hosts), GIF and video export, a server of any kind.

Glossary: *grid* = the picture as rows and columns of character cells (`cell.Grid`). *Step* = one
position of the replay: a frame, then the held frames after the last. *Wasm module* = the compiled
program.

Reference: a feasibility test compiled the packages for `GOOS=js GOARCH=wasm` without changes:
5.2 MB, 1.4 MB gzipped, and one frame of a small history rendered in 16 ms under Node.

## R1. A static page

**User story:** as a maintainer, I want the player to be files on GitHub Pages, with nothing to
run.

1. The player SHALL be one HTML page, one script, the wasm module and Go's `wasm_exec.js`. It
   SHALL need no build tool, no package manager and no server code to be used.
2. The page SHALL work when served from any path (for example `/repolapse/play/`), with relative
   addresses only.
3. The page SHALL make no request to any other site than the one that serves it and the address
   given in `src` (R2). It SHALL load no script, font, image or style from elsewhere.
4. `wasm_exec.js` SHALL come from the same Go version that built the wasm module.

## R2. Loading a history

**User story:** as a visitor, I want to open a link and watch, or open my own file.

1. `?src=ADDRESS` SHALL load the history file at that `https://` address. A file ending in `.gz` or
   starting with the gzip signature SHALL be read as compressed; the decoder is the Go one.
2. WHEN the address is not `https://`, the page SHALL refuse it with a message. A relative address
   SHALL be allowed and means a file on the same site.
3. The page SHALL also accept a file chosen with a button, or dropped on the page. This needs no
   network, and works with a private file.
4. The page SHALL show what is happening: loading, decoding, and the error when it fails (network,
   server answer, not a history file, file too large), in one plain sentence, with the reason.
5. A file larger than the limit of `docs/history-format.md` (64 MB decompressed) SHALL be refused
   with the same message as the terminal gives.
6. Nothing from the file SHALL be written into the page as HTML. Text from the file (author names,
   file names, subjects) SHALL only be painted on the canvas or set as text (`textContent`).

## R3. Playing

**User story:** as a visitor, I want to watch, pause and move around the replay.

1. The page SHALL play on its own once loaded, unless the visitor prefers reduced motion (R7).
2. The replay SHALL last 60 seconds at 12 frames per second by default, as in the terminal.
   `?duration=SECONDS` and `?fps=N` SHALL change that, within the same limits as the command.
3. The page SHALL keep the pace: step `n` is shown no earlier than `(n-1)` periods after the
   start, and a slow machine SHALL skip drawing, not slow the replay, as the terminal does. The
   city SHALL still be updated at every frame.
4. After the last frame the last picture SHALL stay, with the summary, for the held frames, and
   then the replay SHALL stop on it. `?loop=1` SHALL start it again.
5. Controls SHALL be: play and pause, restart, and a bar to seek to any step. Keys: space for play
   and pause, left and right to move by one second, `Home` to restart, `f` for full screen.
6. WHEN the visitor seeks, the picture SHALL be the one the replay has at that step, the same as
   if it had been played up to there.
7. `?t=SECONDS` SHALL start at that point, and the page SHALL keep the address in step with
   nothing: it SHALL NOT change the address while playing.

## R4. The picture

**User story:** as a visitor, I want the same city I see in the terminal.

1. The page SHALL ask the wasm module for the grid of each step and paint it on a canvas, cell by
   cell, with the colours of the grid exactly.
2. The block characters the skyline is built from (full, half, quarter and the eighths blocks)
   SHALL be painted as rectangles, not as font glyphs, so that there are no gaps or overlaps
   between cells, whatever the font.
3. Every other character SHALL be painted in the cell where it belongs, one cell at a time, so that
   a font with another width cannot move the text. A wide character SHALL take two cells.
4. The canvas SHALL be sharp on high-density screens (it is scaled by the device pixel ratio).
5. The grid SHALL fill the window: the number of columns and rows follows the size of the window
   and the size of a cell, within 80×24 and 200×60, and the picture is centred. WHEN the window
   changes the city SHALL adjust and the replay go on, as when a terminal is resized.
6. WHEN the window is smaller than 80×24 cells, the page SHALL scale the cells down, to a minimum
   size, before refusing to draw.

## R5. Wasm interface

**User story:** as a maintainer, I want a small, stable surface between the page and the program.

1. The wasm module SHALL expose one object with these operations: load a file (bytes) and return
   the name, the source address, the numbers of commits, authors and files, and whether it is
   anonymized; set the grid size; set the number of frames and the frames per second; render a step
   into buffers the page provides.
2. A picture SHALL be handed over as three buffers: one 32-bit code per cell, and three bytes per
   cell for each of the two colours. The module SHALL NOT build one JavaScript object per cell.
3. Operations SHALL report an error as a message, never as a crash of the module. A history that
   makes the program panic SHALL be caught and shown as an error.
4. The picture of a step SHALL be the one the terminal draws for that step at the same size
   (checked by a test that compares the grid, not by eye).

## R6. Embedding

**User story:** as the gallery, I want to show a history inside my own page.

1. `?embed=1` SHALL hide everything but the canvas and a small play and pause control, and SHALL
   NOT use full screen or keys unless the frame has focus.
2. The page SHALL be allowed in a frame by any site (no frame-blocking header can be set on GitHub
   Pages, and the page SHALL NOT try to forbid framing).
3. The page SHALL send a message to its parent window when the replay ends, with its name, so the
   parent can go on to the next.

## R7. Accessibility and preferences

1. The canvas SHALL have a text alternative: the summary line (name, commits, authors, files,
   buildings) in an element that screen readers read, and updated at the end.
2. Every control SHALL be reachable and usable with the keyboard, have a visible focus and a name.
3. WHEN the visitor prefers reduced motion, the page SHALL NOT start playing: it SHALL show the
   last picture (the summary) with a play button.
4. Colours of the controls SHALL have a contrast of at least 4.5 : 1 against their background,
   and follow the light or dark scheme of the visitor.
5. The page SHALL be usable on a phone: a tap plays and pauses, and the controls are at least 44
   pixels high.

## R8. Safety

1. The page SHALL carry a Content Security Policy that allows scripts and the wasm module from the
   page's own site only, and connections to `https:` only.
2. A file from the network SHALL be treated as hostile: the size limit applies while reading, the
   module has no way to reach the network or the file system, and the page never evaluates text
   from the file.
3. The page SHALL NOT store anything (no cookie, no local storage) and SHALL NOT send anything to
   anyone.

## R9. Size and speed

1. The wasm module SHALL be at most 2 MB gzipped.
2. For the history of a small repository the first picture SHALL be on the screen within one second
   of the file arriving.
3. A 120×40 grid SHALL play at 12 frames per second on an ordinary laptop. The Go history (about
   70 000 commits, 4.5 MB gzipped) SHALL load in the browser in at most about ten seconds, and the
   page SHALL show progress while it does. If it cannot, the task that measures it says so, and the
   limit of the gallery is set from the measure.

## R10. Build and release

1. One command SHALL build the page into a folder: `go build` for the wasm module with the
   `js`/`wasm` target, `wasm_exec.js` copied from the same toolchain, and the static files.
2. CI SHALL compile the wasm target on every change, so that a change that breaks it is seen at
   once, and SHALL run the tests of the web interface under Node.
3. A release SHALL build the page from the tag and publish it to GitHub Pages. The address of the
   page SHALL appear in the README.
4. The page SHALL show the version of the program that built it.
5. No new third-party Go dependency SHALL be added, and no JavaScript dependency at all.
