# Ideas backlog

Not planned yet. Each item needs a spec before work starts.

## Playback controls (CLI and web player)

- Total duration of the replay, chosen by the user (exists as `--duration`; the web page does not expose it).
- Pace: a fixed number of commits per second.
- Pace: real time over replay time (for example one day of history per second).
- Show or hide the final summary.
- Further settings as the tool grows: other animation styles, parameters that change the logic.

Design note: keep one options structure shared by the CLI flags and the web link parameters, so a
setting added once is available in both.

## Gallery

- Catalog page with an embedded player (done: the gallery on the project site,
  <https://ctaverna.github.io/projects/repolapse/gallery/>).
- Metadata per entry: title, repository URL, commit count, date of export.
