# Tasks: the web player

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at (tasks 4 and 6) or needs a decision or an action of the owner (task 7). Requirements refer to
`requirements.md`.

- [x] 1. Share the replay set-up
  - [x] 1.1 `internal/replay`: `New`, `Steps`, `SetSize`, `Grid(step)` with forward jumps and a
        rebuild for going back.
  - [x] 1.2 Use it from `cmd/repolapse` (play, snapshot, plain) for building the city and counting
        steps, with no change of output.
  - [x] 1.3 Tests: a jump equals frame-by-frame; going back equals a fresh run; existing golden and
        player tests pass unchanged; a benchmark of a seek back on the Go history (gated).
  - _Requirements: R3.6, R5.4_

- [x] 2. The wasm module
  - [x] 2.1 `cmd/repolapse-web`: `load`, `setSize`, `render`, `summary`, with `recover` and error
        results; no goroutines that outlive a call.
  - [x] 2.2 `scripts/build-web.sh`: builds the module and copies `wasm_exec.js` from the same
        toolchain.
  - [x] 2.3 Measure under Node: size gzipped, load time and frame time for a small history and for
        Go's (about 70 000 commits). Write the numbers in the design. Stop for a decision if the
        Go history takes more than about ten seconds to load: whether to stream the decoding or
        to state a smaller limit for the gallery.
  - _Requirements: R5, R9_

- [x] 3. The painter
  - [x] 3.1 `web/player.js`: cell measure, backgrounds by runs, block table, `fillText` for the
        rest, device pixel ratio, changed cells only.
  - [x] 3.2 Node tests with a recording canvas; the block table against the characters the Go
        drawing uses (a Go test writes the list into a file the Node test reads).
  - _Requirements: R4_

- [x] 4. A first page that plays
  - [x] 4.1 `web/index.html` and `style.css`: canvas, controls, error and loading messages.
  - [x] 4.2 `player.js`: load from `?src` and from a chosen or dropped file, the timing loop,
        seek, keys, resize, full screen, `?duration`, `?fps`, `?t`, `?loop`.
  - [x] 4.3 Screenshots with the browser tool, of a small history and of this repository's, at two
        sizes, next to `repolapse snapshot` of the same frames.
  - Stop for review: the look of the canvas (blocks, text, colours) and of the controls.
  - _Requirements: R1, R2, R3, R4_

- [x] 5. Preferences, accessibility, embedding, safety
  - [x] 5.1 Reduced motion, text alternative, focus, contrast, touch.
  - [x] 5.2 `?embed=1` and the end message.
  - [x] 5.3 The CSP, address checks (https only, relative allowed), no storage; tests for the
        checks.
  - _Requirements: R2.2, R2.6, R6, R7, R8_

- [x] 6. Look again, in a real browser
  - Open the page with the browser tool on a local server bound to 127.0.0.1, play an exported
    history and the Go history, seek, resize, switch dark and light, reduced motion, embed.
  - Stop for review.
  - _Requirements: R3, R4, R7, R9_

- [x] 7. Build, CI and publishing
  - [x] 7.1 CI: compile the wasm target, run the Node tests (Node is on the runners).
  - [x] 7.2 Release workflow: build with the script and publish to Pages under `/play/`; the
        version on the page.
  - [x] 7.3 README: the address of the player, how to make a link (`?src=`), how to play a local
        file.
  - Needs the owner: turn on GitHub Pages for the repository (Settings, Pages, source: GitHub
    Actions). Stop before any commit or push, as always.
  - _Requirements: R10_

- [x] 8. Review point
  - Run build, vet (also for `GOOS=js GOARCH=wasm`), gofmt, golangci-lint, tests, and the Node
    tests. Update `docs/` with the web player and its measures.
  - Stop for review. No commit unless asked.
