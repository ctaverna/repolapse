# Tasks: building plan, city simulation and `--plain` output

Work one task at a time. Stop after each task for review. Requirements refer to `requirements.md`.

- [x] 1. Schedule
  - Add `internal/scene/skyline/schedule.go`: `Schedule(commits, frames)`.
  - Tests: length, non-decreasing, last = n, first ≥ 1, bonus cap, empty input.
  - _Requirements: R3_

- [x] 2. Building plan
  - [x] 2.1 Peaks and ancestors: `internal/plan` with the one-pass peak sampling.
  - [x] 2.2 Threshold search, split, groups, suburbs, ordering, `Lookup`, `Member`.
  - [x] 2.3 Tests on `internal/testrepo` repos: each path in exactly one building, 12 to 30 buildings
        on a repo large enough, deterministic across 20 runs.
  - _Requirements: R1_

- [x] 3. City state
  - [x] 3.1 `City`, `Building`, `Update`, `applyUntil`, building states, dynamic names.
  - [x] 3.2 Tests: totals match `ls-tree`, authors match shortlog, add/delete/modify cases, merges.
  - _Requirements: R2, R6_

- [x] 4. Camera and scale
  - `NICE`, `initScale`, `updateScale`, floors.
  - Property tests: never decreases, step ≤ 25%, pull-back spans frames, spike settles.
  - _Requirements: R4_

- [x] 5. Plain output and command
  - `internal/plain.Write`; a `--plain` flag on the root command, with `--since`, `--until`,
    `--duration`, `--fps`; plain also when stdout is not a terminal.
  - Golden tests on two small repos.
  - _Requirements: R5_

- [x] 6. Integration check on Go history
  - Test gated by `REPOLAPSE_TEST_GO_REPO`; run the reference checker when
    `REPOLAPSE_CHECK_PLAIN` is set.
  - Record timing for 12,795 commits.
  - _Requirements: R5_

- [x] 7. Review point
  - Run build, vet, gofmt, golangci-lint, tests. Update `docs/` with the algorithm notes.
  - Stop for review. No commit unless asked.
