# Roadmap

Ideas for new features, in phases. Each phase needs a spec before work starts. Option names are
provisional. Settings that change the picture should be available both as CLI flags and as web
link parameters.

## Phase 1: focus

Show only what matters to the viewer.

- **Path filters** (`--exclude`, `--only`): leave out vendored or generated files, or replay a
  single folder. Applied before the plan is built, so the picture is laid out on the remaining
  files. Also for `export`, so that a filtered file plays in the browser.
- **Highlight an author** (`--highlight NAME`): the author keeps their colour, the others turn grey.
  Not a filter: changes are relative to the previous commit, so dropping an author's commits would
  make the set of files wrong.

To settle: the pattern syntax; what happens to commits left with no changes, and to the counts.

## Phase 2: pace

- **Calendar pace** (`--pace commits|time`): screen time follows the dates instead of the number of
  commits, with a limit on long silences.

To settle: how it combines with `--duration`; commits whose dates go backwards.

## Phase 3: recording

- **`repolapse record`**: write the replay to an MP4 or a GIF file, with the options of the replay. The
  program draws every frame itself, as the web player does, so no terminal is recorded. MP4 needs
  ffmpeg on the machine; GIF needs nothing.

Command line only. The web player does not record: what it plays was made with the command line, and
a link shares it better than a file.

## Phase 4: command tree

- **One command for each way to draw**: `repolapse terminal` is the replay of today, and stays the default.
  `-o FILE` saves what it shows: a video, a GIF, or one picture (PNG). `record` and `snapshot` go away.

Spec: `.kiro/specs/command-tree/`.

## Phase 5: arcade

- **`repolapse arcade`**: a page for the browser that replays the history as a pixel-art mine, beside the
  terminal. Two styles: *authors*, where each person digs a shaft as deep as the calendar, and *sediments*,
  where files sink and cool until someone changes them. One HTML file, with nothing to install.

Spec: `.kiro/specs/arcade/`.

## Phase 6: saving the arcade

- **`arcade -o` with `.mp4`, `.gif` and `.png`**. Phase 5 makes its replay repeatable, step by step.

The program drives a browser of the machine, with no window, one frame at a time: Chrome, Chromium or Edge, and
ffmpeg for a video. A video of the defaults takes about 2 to 3 minutes and weighs 12 to 100 MB; a GIF, about 20 to 23
seconds long, 5 to 11 seconds and 14 to 23 MB. Tried with Chrome, by hand on macOS
and by the CI on Linux and Windows; not yet with Edge or Chromium.

Spec: `.kiro/specs/arcade-save/`.

## Phase 7: the panel of the arcade

- **A panel in the page** for the view, the length, the speed, the highlighted author and what is drawn, with the
  choices in the address. `--hud` and `--scenery` for `repolapse arcade`. It comes before phase 6, which can then save
  a picture with those choices.

Spec: `.kiro/specs/arcade-panel/`.

## Phase 8: the arcade in the web player

- **The two views in the player**, where the history and the program are in the browser already, so that the files
  and the dates can be chosen there too. The pages of `repolapse arcade` stay small and hold only what was chosen.

To settle: `since` and `until` in the player, which reads dates only; the size of the player with the arcade in it.
