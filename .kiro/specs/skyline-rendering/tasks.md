# Tasks: drawing the skyline

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at (tasks 3 to 6) or needs a decision. Requirements refer to `requirements.md`.

- [x] 1. Cell grid and terminal encoder
  - [x] 1.1 `internal/cell`: `RGB`, `Cell`, `Grid`, `Put`, `Text`, `Fill`, `Lerp`, `Scale`, clipping row.
  - [x] 1.2 `internal/out/term`: `Encode`, colour modes, `Detect`, `NO_COLOR`.
  - [x] 1.3 Tests: clipping, wide and combining runes, runs, mode reduction, no trailing newline.
  - _Requirements: R1, R8_

- [x] 2. Animation state in `Update`
  - [x] 2.1 `SetLayout`; building positions, slots and eased heights.
  - [x] 2.2 Lit windows and their ageing; cranes; demolition progress.
  - [x] 2.3 Sky clock, sunrise and sunset, featured commit.
  - [x] 2.4 Tests: determinism, sky limits and flips on synthetic and Go histories, resize without jump.
  - _Requirements: R2, R3, R4.9, R7.5_

- [x] 3. Render the sky and the street
  - Sky gradient, stars, sun and moon, street, cars. Snapshots at night, dawn, noon and dusk.
  - _Requirements: R3, R4.8_

- [x] 4. Render the buildings
  - Bodies, windows, six roofs, four window patterns, sub-row heights, clipping, scaffolding,
    cranes, rubble, lit windows. Snapshots of a small city and of the Go city in 2012.
  - _Requirements: R4_

- [x] 5. Labels, header, billboard, ticker, summary
  - Names and district brackets, large and small date, building news, billboard, ticker, summary.
  - Size matrix test (80×24 to 200×60, and tiny sizes).
  - _Requirements: R6, R7_

- [x] 6. The zoom cue
  - [x] 6.1 Render candidates A, B and C behind a development flag; produce snapshot strips of a
        pull-back (about 10 consecutive frames each).
  - [x] 6.2 Choose one with the maintainer; remove the others and the flag.
  - [x] 6.3 Tests: no announcing text, unchanged buildings never grow, cue size under 15%.
  - _Requirements: R5_

- [x] 7. `snapshot` command and performance
  - `repolapse snapshot` with `--frame`, `--at`, `--size`, `--color`.
  - Golden frames for two small repositories; benchmark at 120×40 and 200×60.
  - Go-history test (gated) for R3.2, R3.3 and R5.6.
  - _Requirements: R9, R10_

- [x] 8. Review point
  - Run build, vet, gofmt, golangci-lint, tests. Update `docs/algorithms.md` with the drawing.
  - Stop for review. No commit unless asked.
