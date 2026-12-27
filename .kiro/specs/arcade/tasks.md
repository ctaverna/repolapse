# Tasks: arcade

Work through the tasks in order. Stop at the review points, when a decision is needed that the spec
does not settle, and before any commit, push or tag. After each task run `go build ./...`,
`go vet ./...`, `gofmt -l .`, `golangci-lint run ./...` and `go test ./...`, and from task 4 also the
tests in Node.

- [x] 1. The base of the data
  - [x] 1.1 `internal/arcade`: intervals, length, people, types of file.
  - [x] 1.2 Tests: the table of `design.md`, times that go back, extreme times, one commit, the spellings that
        are joined and those that are not.
  - _Requirements: R3, R4.4, R7.1_

- [x] 2. The data of the two views
  - [x] 2.1 Authors: spans, lanes, pauses, tunnels, the highlighted person.
  - [x] 2.2 Sediments: groups, sampling, changes of each interval.
  - [x] 2.3 Tests: no two people in a lane at one time, every commit counted once, the files at the end
            equal to those of the history, a golden file, a fuzz test.
  - _Requirements: R4.1 to R4.3, R4.7, R5.1, R5.2, R7.3_

- [x] 3. Keywords
  - [x] 3.1 The lists of words, the score, the limits for each view.
  - [x] 3.2 Tests: a table of subjects in English and Italian, the limits, no subjects.
  - _Requirements: R4.5, R5.8, R6_

- [x] 4. The page and the simulation
  - [x] 4.1 The page: template, policy, font, data. The scripts, from those of the prototype, with
        readable names, and comments and texts in English.
  - [x] 4.2 Fixed steps, seeded generator, the interface of R8.5.
  - [x] 4.3 The simulation of the sediments apart from its drawing; tests in Node.
  - _Requirements: R2.1 to R2.3, R2.8, R2.9, R5.3 to R5.9, R8,
    R9.5_

- [x] 5. The command
  - [x] 5.1 Flags, output file, temporary page, browser on the three systems, help.
  - [x] 5.2 Tests with a stand-in browser: options, exit codes, clean up, an existing file kept after an
            error.
  - _Requirements: R1_

- [x] 6. Review point 1
  - Stop: show both views on a small, a medium and a large history, beside the prototype.

- [x] 7. The controls
  - [x] 7.1 Buttons, keys, address, pointer, reduced motion, narrow screens.
  - [x] 7.2 `--highlight` in both views.
  - _Requirements: R2.4 to R2.7, R2.10, R4.8, R7.2 to R7.5_

- [x] 8. Browsers and speed
  - [x] 8.1 The test in a browser, in the CI, from disk and with hostile names.
  - [x] 8.2 Firefox and Safari by hand; time and size on every history of the gallery.
  - _Requirements: R2.2, R2.9, R9.3, R9.6_

- [x] 9. Documents and release
  - [x] 9.1 README, `docs/algorithms.md`, help, licence of the font, the check of the web build.
  - _Requirements: R1.8, R9.1, R9.2, R9.7_

- [x] 10. Review point 2
  - Stop: show the highlight, the speeds and the page in the three browsers.
  - No commit unless asked.
