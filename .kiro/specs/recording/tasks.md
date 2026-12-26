# Tasks: recording

Work through the tasks in order. Stop at the review points, when a decision is needed that the spec
does not settle, and before any commit, push or tag. After each task run `go build ./...`,
`go vet ./...`, `gofmt -l .`, `golangci-lint run ./...` and `go test ./...`.

- [x] 1. The painter
  - [x] 1.1 `internal/raster`: `Layout`, drawn symbols, built-in font, repainting of the changed cells.
  - [x] 1.2 Tests: borders of the shapes, the table against `web/painter.js`, wide characters, the empty box, the
        symbols of every scene, repainting against painting from nothing, golden frames.
  - _Requirements: R1.5, R2.2, R2.3, R3.1, R3.2, R3.3, R3.5_

- [x] 2. GIF
  - [x] 2.1 `internal/out/gif`: the streaming writer and the reduction of colours.
  - [x] 2.2 Tests: decoding with the standard library, exact colours up to 255, delays, equal frames, same
        bytes twice, memory that does not grow with the length.
  - _Requirements: R2.5, R5_

- [x] 3. The command, for GIF
  - [x] 3.1 `cmd/repolapse/record.go`: flags, limits, 20 seconds for `auto`, temporary file,
        progress, interruption, help.
  - [x] 3.2 Tests: options and exit codes, clean up, an existing file kept after an error.
  - _Requirements: R1, R2, R6_

- [x] 4. Review point 1
  - Stop: show a GIF of each style, and a frame of each size of R2.1.

- [x] 5. MP4
  - [x] 5.1 `internal/out/mp4`, and `.mp4` in the command.
  - [x] 5.2 Tests with a stand-in program (missing, without the encoder, failing, killed) and, when it is
        there, with ffmpeg: size, rate, number of frames, colours.
  - _Requirements: R1.4, R4, R6.1_

- [x] 6. `--font`
  - [x] 6.1 The second font, the line about missing characters, tests with broken files.
  - _Requirements: R3.4, R3.5, R3.6_

- [x] 7. Documents and release
  - [x] 7.1 README and help; licences in the release archives (`.github/goreleaser.yaml`).
  - [x] 7.2 Check that the web build has not grown; cross builds; time on the largest saved history.
  - _Requirements: R6.5, R7_

- [x] 8. Review point 2
  - Stop: show an MP4 of each style, one `vertical` and one `square`, and one with `--font`.
  - No commit unless asked.
