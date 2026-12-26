# Design: command tree

## The tree

```
repolapse [terminal] [options] REPO          play it, drawn with characters
                     -o FILE.mp4|.gif        save the replay
                     -o FILE.png [--at DATE] save one picture
repolapse export [options] REPO              the history as a file
repolapse stats [options] REPO               the numbers of a history
repolapse help [COMMAND]
```

`arcade` will be a second drawing command: `arcade REPO` plays, `arcade -o FILE.html` saves.

| Before | After |
|---|---|
| `repolapse REPO` | the same |
| `repolapse record -o F.mp4 REPO` | `repolapse terminal -o F.mp4 REPO` |
| `repolapse snapshot --summary REPO` | `repolapse terminal -o F.png REPO` |
| `repolapse snapshot --at DATE REPO` | `repolapse terminal -o F.png --at DATE REPO` |
| `repolapse snapshot --frame N`, `--size 100x30`, `--color` | removed |

## Where the code goes

- `cmd/repolapse/main.go`: only the choice of the command, the version and the general help. The
  commands are in a table (name, one line, function), which the help reads.
- `terminal.go` (from `main.go` and `play.go`): the flags, and the choice between playing, text, and a file.
- `save.go` (from `record.go`): formats, sizes, the loop over the frames. A third format, PNG, with a
  sink that keeps the one picture. `tempfile.go` and `progress.go` come out of it, for `arcade` to use.
- `options.go`: the groups of flags shared by the commands (`dateFlags`, `filterFlags`, `paceFlags`,
  `lookFlags`), the check of R5 and the help in groups.
- `snapshot.go` is removed.

## Options that do not apply

After parsing, `fs.Visit` gives the options that were written. A table says for each of them the outputs
where it works (screen, text, video, picture); the first that does not fit is refused. The table is also
what the help prints beside the option, so the two cannot differ. `--color` with the text output stays
accepted: today it is, and a script may give it.

## One picture

- The frame is found on the schedule of the replay: the first that shows a commit with an author date
  not before `--at`: the commit a style puts on show, which for the skyline is held for a while. It is the
  search of `snapshot`, moved to `internal/replay` as `Replay.StepAt(date)`.
- The scenes are advanced frame by frame up to it, as in the replay, because a frame depends on those
  before. The painter draws only the last one.
- The final picture is the last step of the replay. With the summary it is `Look.WithSummary()`.
- `image/png` with the best compression. The pixels are opaque.

## Help

`flag.PrintDefaults` cannot group, and writes long options with one dash. A small printer takes the
flags of a set in the order of the groups. `flag` accepts both `-only` and `--only`, and this does not
change.

## Alternatives

- `record` with the styles of every drawing command: one list that mixes two different things, and
  options that work for some of its values.
- `terminal record`, `arcade record`: one more word to learn, where adding `-o` to the command in use is
  enough.
- One `play` for all the styles: the style would decide whether a terminal or a browser opens.
- Keeping the old names hidden: more code and tests for commands that few people have used.
- Printing one frame in the terminal: it was for development. A PNG shows the same, and can be attached
  to a bug.
