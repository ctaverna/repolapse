# Tasks: seasons and traffic in the city

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at or needs a decision. Requirements refer to `requirements.md`.

- [x] 1. Traffic
  - State, spawn rules, removal, drawing; remove the fixed cars; tests.
  - _Requirements: R2_

- [x] 2. Season state and trees
  - `season.go`, `trees.go`, tests for the state and for the colours.
  - Stop: `snapshot` of the four seasons for a look at the trees.
  - _Requirements: R1.1, R1.2, R1.3, R1.6, R1.7_

- [x] 3. Particles and month in the header
  - `particles.go`, month name, tests.
  - Stop: `snapshot` of spring, autumn and winter.
  - _Requirements: R1.4, R1.5_

- [x] 3b. Avenue and scenery options
  - Replace the trees behind the buildings by an avenue between the buildings and the street;
    `--scenery` on the replay and on `snapshot`; tests.
  - Stop: `snapshot` for a look at the avenue.
  - _Requirements: R1.3, R3_

- [x] 3d. Small date, optional board and summary
  - Plain date, three-row header, `--hud`, summary hold of 12 seconds; tests.
  - _Requirements: R4_

- [x] 3e. Calendar of the year
  - `calendar.go`: matrix of the year, bar on narrow screens, each year starts again, days outside
    the replay off; `--hud calendar`; tests.
  - _Requirements: R5_

- [x] 3c. Scenery and panels in the web player
  - `scenery=` and `hud=` in the address, passed to the city.
  - _Requirements: R3.4_

- [x] 4. Goldens and checks
  - Rewrite golden files, update the list of characters, run all checks, look at a real replay.
  - _Requirements: R3_
