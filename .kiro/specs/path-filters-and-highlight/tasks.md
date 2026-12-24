# Tasks: path filters and author highlight

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at, when a decision is needed that the spec does not settle, and before any commit, push or tag.
Requirements refer to `requirements.md`.

- [x] 1. The matcher
  - [x] 1.1 `internal/pathfilter`: segment matcher with `*`, `?`, sets and escapes; `**`;
        anchoring; directory match; `Compile` with its errors; `Selected`.
  - [x] 1.2 Table tests for every rule of R1, the refused patterns, and a fuzz test.
  - _Requirements: R1, R5.1_

- [x] 2. The filter on the history
  - [x] 2.1 `history.Filter` and `Stats`, in `internal/history/filter.go`.
  - [x] 2.2 `source.Options.Filter`, applied at the end of `Open` for a directory, a URL and a
        file; `ErrNoFiles`.
  - [x] 2.3 Tests of the design: folder, exclude, both, commit left empty, empty commit dropped, no
        file left, `--since`, history file.
  - _Requirements: R2.2, R2.3, R2.4, R2.6, R2.7, R2.8, R5.2, R5.4_

- [x] 3. The flags
  - [x] 3.1 `filterFlags` for the replay, `snapshot`, `stats` and `export`; the report line;
        exit codes; `export` with `--max-commits` and `--anonymize` after the filter.
  - [x] 3.2 Round-trip test of R5.2 and tests of the messages.
  - [x] 3.3 README and help text for `--exclude` and `--only`.
  - _Requirements: R2.5, R2.8, R2.9, R2.10, R5.5_
  - Stop: run `repolapse --only` on a real folder of this repository and `snapshot` of a
    filtered city, for a look at the layout.

- [x] 4. Highlight
  - [x] 4.1 `Look.Highlight`, the name check and `ErrUnknownAuthor` in `internal/replay`.
  - [x] 4.2 `SetHighlight` and `grey` in `skyline` and `territory`; every colour use goes through
        `City.Color` and `Map.colors`.
  - [x] 4.3 `--highlight` in `lookFlags`; README and help text, with the note on `--color none`.
  - [x] 4.4 Tests of colours in each scene, plain output unchanged, unknown name, with a filter.
  - _Requirements: R3, R5.3, R5.5_

- [x] 5. The web player
  - [x] 5.1 `parseParams` for `exclude`, `only` and `highlight`, with limits and warnings.
  - [x] 5.2 `webapi.Options`, `LoadWith` with the filter, `Configure` with the highlight, the
        wasm bridge, messages in the status line.
  - [x] 5.3 `docs/web-player.md`; tests in `web/test` and `internal/webapi`.
  - _Requirements: R4, R5.5_

- [x] 6. Review point
  - Build, vet, gofmt, golangci-lint, tests; cross builds; measure the cost of the filter on a
    large history (R5.4).
  - Look at `--highlight` on the three styles, on a light and a dark scenery, and at the grey
    factor of the design: this needs the maintainer's eyes.
  - Look at the web player with the three parameters.
  - No commit unless asked.
