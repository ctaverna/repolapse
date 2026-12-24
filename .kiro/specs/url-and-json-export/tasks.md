# Tasks: input from a URL and JSON export

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at or needs a decision. Requirements refer to `requirements.md`.

- [x] 1. Measure before fixing the format
  - Clone the Go repository blobless and time `history.Load` on it. Check that `.mailmap` works in
    a bare blobless clone and that no blob is fetched for `diff-tree --no-renames`.
  - Write a throwaway encoder for the format in `design.md` and measure the size of the Go history,
    plain and gzipped.
  - Stop for a decision if the gzipped size of the Go history is above about 5 MB: whether
    `--max-commits` refusing is enough (R3.4).
  - _Requirements: R1.8, R2.5, R3.4_

- [x] 2. History file: encode and decode
  - [x] 2.1 `internal/histfile`: structs, `Encode`, `Decode`, version and size checks, gzip.
  - [x] 2.2 `docs/history-format.md`.
  - [x] 2.3 Tests: golden file, round trip on a synthetic and on this repository, errors for
        bad index, bad status, wrong version, oversized input; `FuzzDecode`.
  - _Requirements: R2, R4.3, R4.4, R7_

- [x] 3. `export` command and file input
  - [x] 3.1 `internal/source.Open` for directory and file; switch `cmd/repolapse` to it.
  - [x] 3.2 `repolapse export` with `-o`, `--since`, `--until`, `--max-commits`, summary line.
  - [x] 3.3 Tests: every command accepts a file; `--plain` of the file equals `--plain` of the
        directory (R4.2).
  - _Requirements: R3, R4_

- [x] 4. Anonymize
  - `internal/histfile/anon.go`, `--anonymize`, the warning line when it is not used.
  - Check how the drawing uses names and extensions (see design) and keep what it needs.
  - Tests: no original name, path part or subject appears in the output; stable across runs;
    the anonymized city has the same shape (building count, floor counts) as the original.
  - Stop: render `snapshot` of an anonymized history for a look at the labels.
  - _Requirements: R5_

- [x] 5. Input from a URL
  - [x] 5.1 URL checks and refusal table (R6.2).
  - [x] 5.2 `history.Clone` with the options in `design.md`; the temporary directory and its
        cleanup on success, error, interrupt and closed pipe.
  - [x] 5.3 `--clone-timeout`, the one-line errors, progress on a terminal only.
  - [x] 5.4 Tests: the refusal table, cleanup, timeout; the HTTP clone test when
        `git http-backend` exists; a gated test on a small public repository.
  - _Requirements: R1, R6_

- [x] 6. Documentation and review point
  - README: usage of a URL, `export`, `--anonymize`, and a note on what a history file contains.
  - Run build, vet, gofmt, golangci-lint, tests. Update `docs/algorithms.md` if the data flow text
    changes.
  - Stop for review. No commit unless asked.
