# Tasks: the terminal player

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at, when a decision is needed that the spec does not settle, and before any commit, push or tag.
Requirements refer to `requirements.md`.

- [x] 1. The player loop
  - [x] 1.1 `internal/out/player`: `Options`, `Result`, `Play`, enter and restore sequences, the
        loop with skipping, held frames, keys and context.
  - [x] 1.2 Tests with a fake clock and a fake terminal: pace, held frames, skipping, restore in
        every exit, keys, resize.
  - _Requirements: R1, R2, R3, R4, R5, R8_

- [x] 2. The command
  - [x] 2.1 `--color`, loading line, terminal size, raw mode, signals, summary line, exit codes.
  - [x] 2.2 Windows virtual terminal processing; cross builds.
  - [x] 2.3 Tests for the command; an end-to-end run on a pseudo-terminal where `script` exists.
  - _Requirements: R1, R6, R7_

- [x] 3. Review point
  - Build, vet, gofmt, golangci-lint, tests; update `docs/`; measure a frame.
  - Look at a run on a real terminal: this needs the maintainer's eyes.
  - No commit unless asked.
