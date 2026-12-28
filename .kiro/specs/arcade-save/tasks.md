# Tasks: saving the arcade

Work through the tasks in order. Stop at the review points, when a decision is needed that the spec does not settle, and
before any commit, push or tag. After each task run `go build ./...`, `go vet ./...`, `gofmt -l .`,
`golangci-lint run --config=.github/golangci.yml ./...`, `go test ./...` and the tests in Node.

- [ ] 1. The browser
  - [ ] 1.1 Try the pipes on Windows, on a runner or a machine. If they do not work, stop: R5.4 has to be decided again.
  - [x] 1.2 The handling of processes shared with `internal/out/mp4`, whose tests pass without a change.
  - [x] 1.3 `internal/browser`: find, start, messages, limits, end, with a stand-in for the tests.
  - _Requirements: R5, R6.2, R8.2, R8.4_

- [x] 2. The page
  - [x] 2.1 `capture.js`, the loop that stops, the width in one place; tests in Node.
  - [x] 2.2 The page in a window is as before: the test in a browser passes without a change.
  - _Requirements: R3.1, R3.3, R3.4, R4.3, R7.1, R8.1, R8.5_

- [x] 3. One picture
  - [x] 3.1 The table of the options for each command; `--at`, `--browser`; the messages and the help.
  - [x] 3.2 `-o FILE.png`, at the end and at a date.
  - _Requirements: R1, R2.1, R4, R6_

- [x] 4. Review point
  - Stop: show the final picture and one with `--at`, in both views, with `--highlight`, and with `--hud none`.

- [x] 5. The video and the GIF
  - [x] 5.1 The steps of each frame, the length of a GIF, the last picture held.
  - [x] 5.2 `-o FILE.mp4` and `-o FILE.gif`, with progress, errors and Ctrl+C.
  - _Requirements: R1, R2, R3, R6_

- [x] 6. Review point 2
  - Stop: show an MP4 and a GIF for each view, with their time and weight.

- [x] 7. Checks and documents
  - [x] 7.1 The test with a real browser, in the CI too.
  - [x] 7.2 Time, memory and weight on every history of the gallery, against R8.3.
  - [x] 7.3 README, `docs/arcade.md`, help, roadmap.
  - _Requirements: R7, R8_

- [x] 8. Review point 3
  - Stop: show the measures and what was not tried. No commit unless asked.

- [x] 9. Last touches
  - [x] 9.1 No text half faded in the last picture.
  - [x] 9.2 Ctrl+C is quick while the page works.
  - [x] 9.3 ffmpeg in the CI on Linux.
  - _Requirements: R3.5, R6.2, R8.6_
