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

- **Terminal**: write the replay as an asciicast file, which other tools turn into a GIF, and as an
  MP4 video. The proof of concept in `repolapse-lab` (`harness/record.sh`) used
  [VHS](https://github.com/charmbracelet/vhs), which needs ffmpeg and ttyd and can write MP4 by
  changing the output extension.
- **Web player**: a button that records the canvas to a video file, MP4 if possible.

To settle: the size of the files; for the terminal MP4, whether to call VHS or ffmpeg from
repolapse or only document the recipe, since both are external dependencies; which video formats
browsers can record, and whether MP4 is among them or needs a conversion step.

## Phase 4: captions and tags

- **Captions** (`--captions FILE`): short texts shown at a given date.
- **Tags** (`--tags`): captions made from the Git tags, such as releases.

To settle: carrying captions in a history file needs version 2 of the format, since a reader refuses
unknown fields; cloning from an address uses `--no-tags` today; what `--anonymize` does with them.
