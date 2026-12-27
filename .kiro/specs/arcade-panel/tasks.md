# Tasks: the panel of the arcade page

Work through the tasks in order. Stop at the review points, when a decision is needed that the spec does not settle, and
before any commit, push or tag. After each task run `go build ./...`, `go vet ./...`, `gofmt -l .`,
`golangci-lint run --config=.github/golangci.yml ./...`, `go test ./...` and the tests in Node.

- [x] 1. The settings and the data
  - [x] 1.1 Save the keywords that Go chooses today for three histories and three lengths, as expected values.
  - [x] 1.2 Candidates and `autoSeconds` in the data; the choice of the keywords in the page; the Go code removed.
  - [x] 1.3 `settings.js`: defaults, reading and writing of the address, with tests in Node.
  - [x] 1.4 `--hud` and `--scenery`, with tests of the options and of the help.
  - _Requirements: R2.1, R2.2, R4.6, R5, R7.2_

- [x] 2. The settings applied
  - [x] 2.1 `Page.apply`: length, highlight and parts change in both views with the place kept.
  - [x] 2.2 The lights off and on again, with the two canvases.
  - [x] 2.3 Tests in Node: same state with the parts on and off, same replay as a page made with that length.
  - _Requirements: R1.3, R2, R3, R4.1 to R4.5_

- [x] 3. The panel
  - [x] 3.1 The gear button, the panel, the keyboard, the focus, the narrow window, full screen.
  - [x] 3.2 The address written at each choice.
  - _Requirements: R1, R5.2, R5.3_

- [x] 4. Review point
  - Stop: show the panel in both views, wide and narrow, and a picture with each part off.

- [x] 5. After the review
  - [x] 5.1 The button of the defaults keeps the view; `t` takes six decimals and nine digits, as before.
  - [x] 5.2 The note about a file that comes back removed, with the code that only it used.
  - [x] 5.3 The picture, the bar and the text fit in the window.
  - _Requirements: R1.2, R6_

- [x] 6. Checks and documents
  - [x] 6.1 The test in a browser; size, and time of each choice, on every history of the gallery.
  - [x] 6.2 README, help, `docs/algorithms.md`.
  - _Requirements: R7_

- [x] 7. Review point 2
  - Stop: show the measures. No commit unless asked.
