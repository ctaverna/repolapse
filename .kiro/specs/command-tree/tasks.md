# Tasks: command tree

Work through the tasks in order. Stop at the review point, when a decision is needed that the spec does
not settle, and before any commit, push or tag. After each task run `go build ./...`, `go vet ./...`,
`gofmt -l .`, `golangci-lint run ./...` and `go test ./...`.

- [x] 1. The commands
  - [x] 1.1 The table of commands, `terminal`, and the short form; the files of `design.md`, with no
            change of behaviour.
  - [x] 1.2 Options after the argument in `stats`; `REPO` everywhere.
  - Check: the tests of the replay and of `--plain` pass without a change.
  - _Requirements: R1.2, R1.3, R1.5, R2, R6, R8.1_

- [x] 2. `-o` in `terminal`
  - [x] 2.1 MP4 and GIF; `record` removed; its tests with the new command line.
  - [x] 2.2 The table of the options that do not apply.
  - Check: a GIF made before the change and one made after are the same file.
  - _Requirements: R1.1, R1.4, R3, R5_

- [x] 3. PNG
  - [x] 3.1 `Replay.StepAt`, the sink, `--at`; `snapshot` removed; its tests moved.
  - _Requirements: R1.4, R4_

- [x] 4. Help
  - [x] 4.1 The general help, the help in groups, where it is printed and with which status.
  - _Requirements: R7_

- [x] 5. Documents
  - [x] 5.1 README (with the table of options in one piece), `docs/algorithms.md`,
            `.github/CONTRIBUTING.md`, the form for bugs, the line in the recording spec. "Snapshot" in
            `docs/releasing.md` and in the release workflow is a word of GoReleaser: leave it.
  - _Requirements: R8.5_

- [x] 6. Review point
  - Stop: show the help of every command, a PNG of each style, and the messages of R5.
  - No commit unless asked.
