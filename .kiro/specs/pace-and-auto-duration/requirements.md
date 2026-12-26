# Requirements: calendar pace and automatic duration

Scope: how the screen time of a replay is shared out and how long a replay is. (1) `--pace
commits|time|auto` chooses between giving each commit the same screen time, as today, and making
screen time follow the dates, with a limit on long silences. (2) `--duration SECONDS|auto` lets the
length come from the history. Both are available as CLI flags and as web link parameters. This is
phase 2 of `.kiro/roadmap.md`, extended with the automatic modes.

Out of scope: a number of commits or of days per second as a way to give the length (see
`.kiro/ideas.md`); recording the choices in a history file (version 1 of the format is not
changed); changing the held last picture and the summary; pace by author date.

Glossary: *gap* = the committer-time difference between two consecutive commits, in seconds, with
a negative difference counted as zero. *Silence* = a gap above zero. *Cap* = the most screen time
one silence may take, as a share of the screen time of all the silences. *Still frame* = a frame after the first in which
no commit is applied. *Busiest frame* = the frame in which most commits are applied. *Active week*
= a week with at least one commit. *History* = the commits left after `--since`, `--until` and the
path filters. *Resolved* = what `auto` turned into for one history.

## R1. Pace

**User story:** as a user, I want to choose whether screen time follows the commits or the dates.

1. `--pace` SHALL take `commits`, `time` or `auto`, in any case, and SHALL be accepted by the
   replay, `--plain` and `snapshot`. Its default SHALL be `auto`, for the replay, `--plain` and
   `snapshot`. A program that wants the schedule of earlier versions SHALL give `--pace commits`.
2. `--duration` SHALL stay the total length of the replay and `--pace` SHALL only decide how that
   length is shared among the commits. The number of frames SHALL NOT depend on the pace.
3. WITH `--pace commits` the schedule SHALL be exactly the one `skyline.Schedule` gives today,
   whatever the history, including the bonus for silences of more than seven days, and the output of
   `--plain` and `snapshot` SHALL be identical to today, byte for byte, for the same frames.
4. WITH `--pace time` the schedule SHALL follow R2.
5. WITH `--pace auto` the program SHALL choose `commits` or `time` for the history, by R4, and SHALL
   then behave as if that value had been given.
6. The commands `export` and `stats` SHALL NOT take `--pace` or `--duration`, as today for
   `--duration`: an unknown flag, exit status 2. A history file SHALL NOT record the pace or the
   length: the format and its version stay as they are, and a file made by an earlier version plays
   with every pace, since every commit of the format already carries its committer time.

## R2. Pace by time

**User story:** as a user, I want a quiet period to look quiet and a busy week to look busy, without
a silence of years holding the picture.

1. The time of a commit SHALL be its committer time (`history.Commit.CTime`), as the gaps of the
   schedule of today are. The date shown on screen stays the author date. A rebased or
   cherry-picked commit can carry an author date far from its committer time; the spec accepts that
   the date on the calendar then does not follow the pace exactly.
2. The gap after a commit SHALL be the committer time of the next commit minus its own, computed so
   that it cannot overflow, and a negative gap SHALL count as zero. The order of the commits SHALL
   NOT change. A commit that goes back in time, or one with a wrong time, SHALL cost at most one
   capped gap.
3. WITH `m` silences, no silence SHALL take more than the share `max(minStillShare, stillMeanFactor / m)`
   of the screen time of all the silences, with `minStillShare` = 2% and `stillMeanFactor` = 4: at
   most four times the mean share of a silence, and never a limit below 2%. Both SHALL be named
   constants. WHEN a silence is longer than that, it SHALL be shortened to the common level that
   makes the longest silences take exactly that share, and every silence below the level SHALL keep
   its length. The tail of R2.4 makes the share of the whole replay a little smaller still.
4. The last commit SHALL have screen time too, equal to the mean of the silences after the cap, so
   that the last commit is not applied only on the last frame.
5. WITH four silences or fewer (`m <= stillMeanFactor`) there SHALL be no cap: the share would be
   the whole. The dates SHALL be followed on every history that has a silence, small ones included.
   WHEN no silence exists (one commit, every commit at the same time, or a history in which the time
   never goes forward), the schedule SHALL be that of `--pace commits`. With two commits, one silence
   exists and each commit takes half of the replay, as with `commits`.
6. The schedule SHALL have max(1, frames) entries, never decrease, apply at least one commit at the
   first frame, apply no more than the number of commits, and apply all of them at the last frame, as
   `Schedule` does. It SHALL be a pure function of the committer times and the number of frames.
7. WITH every committer time a valid `int64`, including the smallest and the largest, the
   schedule SHALL be valid: no panic, no NaN, no value out of range.

## R3. Automatic duration

**User story:** as a user, I want a replay of a reasonable length without choosing a number.

1. `--duration auto` SHALL take the length from the history as
   `seconds = 5.2 × W^0.25 × N^0.12`, where W is the number of active weeks, counted in UTC from the
   committer time in weeks of 604,800 seconds from the Unix epoch, and N the number of commits.
2. The result SHALL be at most 0.5 seconds for each commit, then at least 10 and at most 120
   seconds, then rounded to a whole second, in this order. A history of 20 commits or fewer gets the
   minimum, 10 seconds. The limit per commit only matters between 21 and about 40 commits.
3. It SHALL be computed on the history, so that a window and a filter shorten it, and SHALL be the
   same on every run, on every platform, and in the web player and the terminal.
4. A replay of a few months SHALL come out at about 15 to 30 seconds and one of decades at 1 to 2
   minutes. The measurements of `design.md` give 14 to 28 seconds for synthetic histories of two to
   three months, 38 to 63 for real ones of one to four years, and 61 to 120 for ones of 10 to 30
   years.
5. The number the user gives, `--duration SECONDS`, SHALL keep its rules: positive and finite, no
   other upper limit on the command line.
6. The default of `--duration` SHALL be `auto`, for the replay, `--plain` and `snapshot`. In the web
   player the default SHALL be `auto` too, but for a link with `t` (R7.3).

## R4. Automatic pace

**User story:** as a user, I want the program to use the dates only when they help.

1. `--pace auto` SHALL choose `time` WHEN, on the schedule that `time` would give, no more than
   `autoStillMax` = 50% of the frames are still and the busiest frame holds no more than
   `autoBurstMax` = 5% of the commits. Otherwise it SHALL choose `commits`.
2. The measure SHALL be taken on a reference grid of `autoPaceFPS` = 12 frames for each second of the
   resolved length, so that the choice does not depend on `--fps`.
3. The choice SHALL be the same on every run and every platform, and SHALL be taken on the history,
   after the window and the filters.
4. The two thresholds and the grid SHALL be named constants with a comment that says what they mean.
   They are to be checked on real replays at the review points.

## R5. Length, frame rate and what is held

1. The resolved length, in seconds, SHALL give the frames as `FrameCount` does today
   (`round(seconds × fps)`, at least one), for the replay, `--plain` and `snapshot`.
2. The held last picture (3 seconds, 12 with the summary) SHALL stay outside the length, for a number
   and for `auto`, so the player runs for the length plus the hold.
3. `snapshot --frame N` SHALL refer to the frames of the resolved length, and its message SHALL give
   that range. `--at` and `--summary` SHALL work with every pace. The first frame at or after a date
   is the first one whose commit has that author date or later, as today.
4. The web player SHALL keep the limits of `webapi`: a number of seconds from 0.1 to 600. A resolved
   length is always from 10 to 120 and so inside them.
5. `--since`, `--until` and the path filters SHALL be applied before the length and the pace are
   resolved, for a directory, a URL and a history file, and so SHALL an anonymised file, which keeps
   the committer time of each commit.

## R6. What the user is told

1. WHEN `--duration auto` or `--pace auto` is used, and the error output is a terminal, the replay
   and `snapshot` SHALL print one line to the error output before the picture, with the length and the
   pace that were resolved and which of them came from `auto`, for example
   `replay: 49 s (auto), pace by time (auto)`. The line SHALL NOT be printed otherwise.
2. Nothing SHALL be added to the standard output of `--plain` or `snapshot`, and no line of the
   plain format SHALL change.
3. Nothing else SHALL say what `auto` chose in the terminal: not the line printed when the player
   ends, not `stats`.
4. The web player SHALL give the length and the pace on show, and say which came from `auto`, in a
   tooltip and a text for screen readers on the time in the control bar, and in a line of the options
   panel. It SHALL NOT use the notice box for that: the box stays for what was left out.

## R7. Web link parameters

**User story:** as a user, I want to share a link with the pace and the length I chose.

1. The web player SHALL accept `pace` (`commits`, `time`, `auto`) and SHALL extend `duration` to
   take `auto` as well as a number of seconds from 0.1 to 600. A value of any other kind SHALL be
   ignored: for `pace`, with a message in the notice box, as for the other parameters that are
   left out; for `duration`, as today, with no message.
2. The values SHALL be checked as words and numbers and SHALL never be written to the page as markup.
3. WHEN a parameter is not in the link, or is ignored, the player SHALL use the default of the
   program (R1.1, R3.6), which is held in one place, in Go. The one exception is a link with `t`, which
   shows the same moment as before this work only if the length and the pace are the old ones. So
   a link with `t` and no valid `duration` SHALL play for 60 seconds, the default length of the
   links written before this work, and a link with `t` and no valid `pace` SHALL play with
   `commits`, the only schedule that existed then. Each rule holds whether or not the link has the
   other parameter. A `duration` or a `pace` in the link SHALL always win. The two values are held
   in Go, next to each other.
4. The pace and the length SHALL be applied with the same Go code as the command line, and nothing
   in R7 SHALL read the history file again after it is loaded.
5. The options panel SHALL let the visitor choose the pace and the length, applied at once without
   reading the history file again, as the other switches are. The place in the replay SHALL be kept
   as a share of its length. Each choice SHALL be written into the address as the other switches
   are, and sent to a host page in the message `repolapse-options`. Once the visitor has chosen a
   length, `duration` SHALL be written into the address even when it is the default, and once the
   visitor has chosen a pace, `pace` SHALL be written even when it is the default, so that a `t` in
   the address cannot make the length or the pace ambiguous.
6. `docs/web-player.md` SHALL describe the parameters and the choices of the panel.

## R8. Errors and exit codes

1. An unknown `--pace`, or a `--duration` that is neither a number nor `auto`, SHALL be refused
   before the history is read, with one message that names the flag, and exit status 2. A number
   that is not positive or not finite SHALL give the message and status that it gives today.
2. The values of the flags SHALL be accepted in any case and with surrounding spaces.
3. `auto` SHALL NOT be able to fail on a history that loads: every step of R3 and R4 has a result
   for any history of at least one commit.
4. Other errors and exit codes SHALL be as today.

## R9. Quality

1. The `commits` schedule SHALL have a test that holds its output for a table of histories, taken
   from the code as it is before this work, and the same test SHALL pass after it.
2. The time schedule SHALL have tests for: the invariants of R2.6 on many random histories; the
   cap (no silence over its share, and the level equal to that of a bisection) with `m` of 4, 5,
   199, 200 and 201; no cap with four silences or fewer; the fallback of R2.5; the tail of R2.4; a
   gap of zero; commits that go back in time; one far outlier; the hostile values of R2.7, among them
   the largest and the smallest `int64` next to each other, which overflow a subtraction; and a
   fuzz test of the inputs.
3. The automatic length SHALL have a test of the values of the table in `design.md`, of the clamps,
   of the cap per commit, of the weeks across the epoch and across negative times, and of the same
   result in the terminal and in the web API.
4. The automatic pace SHALL have a test of the table of `design.md`, of the thresholds on both sides,
   and of synthetic histories: a burst of thousands of commits in a day, a steady history, and a very
   small one.
5. Tests SHALL cover the flags, the messages and exit codes, the line of R6.1, the unchanged
   standard output of R6.2, `snapshot` with each pace, a history file and an anonymised one with
   each pace, the web API and link parameters, the 60 seconds of a link with `t` and no
   `duration`, the `commits` pace of a link with `t` and no `pace`, and the choices of the panel without a second decode of the file.
6. README, `docs/algorithms.md` (section 3), `docs/web-player.md` and the help text SHALL describe the
   flags and the parameters.
