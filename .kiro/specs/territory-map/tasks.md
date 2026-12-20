# Tasks: territory map

Work through the tasks in order. Stop at the end of a task only when it ends in something to look
at or needs a decision. Requirements refer to `requirements.md`.

- [x] 1. Replay with a scene interface
  - Extend `scene.Scene`; adapt `skyline.City`; `replay.New` takes a style; check the callers of
    `Replay.City()`. Move or export the schedule and the author colours.
  - The skyline's golden frames and plain output do not change.
  - _Requirements: R1.1, R8.3_

- [x] 2. Territory state
  - `territory.go`: files, groups, birth and death, tile colour, fade, flash, deleted tiles,
    vitality and its scale from the whole history; tests.
  - _Requirements: R2, R3.1, R3.2, R7.1_

- [x] 3. Blocks: scale, layout, drawing
  - `scale.go`, `blocks.go`, `render.go`: levels, easing, ordered split, tile slots, half-block
    drawing, labels with fallback, label tint, header; tests.
  - Stop: `snapshot` at the start, in the middle and at the end of a real history, and a replay to
    judge the growth and the pull-back.
  - _Requirements: R3.3, R4, R6_

- [x] 4. Options and outputs
  - `--style` and `--hud` for the new styles, the error for `--scenery`, plain writer, summary
    hold; tests.
  - _Requirements: R1, R6.2, R7.2_

- [x] 5. Colony
  - `colony.go`: lattice, seeds from peak sizes, edge sets, placement, free site reuse, gap
    between colonies, downsampling, rim by vitality, label on the centre row; tests.
  - Stop: `snapshot` and a replay of the same history as task 3, to judge the shapes and the rim.
  - _Requirements: R5, R3.4_

- [x] 5b. Living colonies
  - Ripple of the plane and halo of specks, both by vitality; tests.
  - Stop: a short recording to judge the motion.
  - _Requirements: R5.8_

- [x] 5c. Panels, outside labels, attraction
  - Billboard and calendar from the city (shared code in `skyline`), labels outside small
    colonies, colonies pulled by shared changes; tests.
  - _Requirements: R1.5, R5.7, R5.9, R6.2_

- [x] 5d. Names and common options
  - Styles renamed `treemap` and `petri`; one set of panels for every style (`scene.Panels`,
    with `ticker` and `header` optional in the city too); `--scenery` for every style, each with
    its own names, parsed by `scene.ParseList`; web switches from the same lists; tests.
  - _Requirements: R1_

- [x] 5e. Style in the web player
  - The panel of the page starts with the style; choosing one keeps the panels and the place,
    turns on the new style's scenery, and writes `style=` in the address. `webapi.Configure`
    takes the style, `webapi.Styles` lists them. Smaller controls in two columns. Browser test.
  - _Requirements: R1.2, R7.4_

- [x] 6. Web player
  - Styles and switches in `webapi`, list of characters, a check in the browser of both styles.
  - _Requirements: R1.2, R7.3, R7.4_

- [x] 7. Goldens, docs and checks
  - Golden frames for both shapes, README and docs, all checks, a real replay of each style.
  - _Requirements: R8_
