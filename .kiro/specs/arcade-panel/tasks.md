# Tasks: the panel of the arcade page

Work through the tasks in order. Stop at the review points, when a decision is needed that the spec does not settle, and
before any commit, push or tag. After each task run `go build ./...`, `go vet ./...`, `gofmt -l .`,
`golangci-lint run --config=.github/golangci.yml ./...`, `go test ./...` and the tests in Node.

- [ ] 1. The settings and the data
  - [ ] 1.1 Save the keywords that Go chooses today for three histories and three lengths, as expected values.
  - [ ] 1.2 Candidates and `autoSeconds` in the data; the choice of the keywords in the page; the Go code removed.
  - [ ] 1.3 `settings.js`: defaults, reading and writing of the address, with tests in Node.
  - [ ] 1.4 `--hud` and `--scenery`, with tests of the options and of the help.
  - _Requirements: R2.1, R2.2, R4.6, R5, R6.2_

- [ ] 2. The settings applied
  - [ ] 2.1 `Page.apply`: length, highlight and parts change in both views with the place kept.
  - [ ] 2.2 The lights off and on again, with the two canvases.
  - [ ] 2.3 Tests in Node: same state with the parts on and off, same replay as a page made with that length.
  - _Requirements: R1.3, R2, R3, R4.1 to R4.5_

- [ ] 3. The panel
  - [ ] 3.1 The gear button, the panel, the keyboard, the focus, the narrow window, full screen.
  - [ ] 3.2 The address written at each choice.
  - _Requirements: R1, R5.2, R5.3_

- [ ] 4. Review point
  - Stop: show the panel in both views, wide and narrow, and a picture with each part off.

- [ ] 5. Checks and documents
  - [ ] 5.1 The test in a browser; size, and time of each choice, on every history of the gallery.
  - [ ] 5.2 README, help, `docs/algorithms.md`.
  - _Requirements: R6_

- [ ] 6. Review point 2
  - Stop: show the measures. No commit unless asked.
