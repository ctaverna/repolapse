# Requirements: the terminal player

Scope: play the replay in the terminal, which is what `repolapse REPO` does when its output is a
terminal. It uses the city (`internal/scene/skyline`), the cell grid and the encoder
(`internal/cell`, `internal/out/term`), which already exist.

Out of scope: GIF and MP4 export, input from a URL, release and distribution. `--plain` and
`snapshot` keep working as they are.

Reference behaviour: the Python program of the benchmark played at a fixed rate on the alternate
screen, skipped drawing when late, and held the last picture for three seconds with a summary.
That is the starting point; what is below is the contract.

Glossary: *frame* = one step of the replay. *Period* = 1 / fps. *Held frames* = the frames after
the last, which show the summary. *Restore* = put the terminal back as it was.

## R1. Playing

**User story:** as a user, I want to run `repolapse REPO` and watch the city grow.

1. WHEN the output is a terminal and `--plain` is not given, the command SHALL play the replay.
2. It SHALL use the alternate screen, hide the cursor and turn off line wrapping, and SHALL draw
   from the top-left corner of the screen.
3. It SHALL draw frame `n` no earlier than `(n-1) × period` after the start, and SHALL keep that
   pace: the replay of `--duration` seconds at `--fps` frames per second SHALL take about that
   time, whatever the speed of the machine.
4. After the last frame, the last picture SHALL stay on screen for three seconds, with the
   summary on it (the frames after the last, called the held frames).
5. Afterwards the program SHALL leave the alternate screen and print one line to the output:
   the name of the repository, the number of commits and authors, the number of files and
   buildings.
6. The exit code SHALL be 0 when the replay ends, or when the user quits with `q`; 130 when it
   is interrupted with Ctrl+C or a signal.

## R2. Late frames are skipped, state is not

**User story:** as a user on a slow terminal, I want the replay to keep its time.

1. A frame SHALL be drawn only if it is less than two periods late. The last frame of the replay
   and the held frames SHALL always be drawn.
2. The city SHALL be updated at every frame, drawn or not, so that skipping a frame never changes
   what the later frames look like.
3. A test SHALL show that a run in which most frames are skipped ends in the same picture as a
   run in which none is.

## R3. The terminal is always put back

**User story:** as a user, I want my terminal intact whatever happens.

1. The player SHALL restore the terminal (colours reset, line wrapping on, cursor shown, main
   screen back, the terminal modes it changed) when the replay ends, when the user quits, on
   Ctrl+C, on SIGINT and SIGTERM, on a write error and on a panic.
2. Restoring SHALL be done once, and SHALL NOT fail if some of it was not done.
3. A panic SHALL still be reported after the terminal is restored, not swallowed.
4. Tests SHALL check, with a fake terminal, that the output ends with the restore sequence in
   each of these cases.

## R4. Keys

1. When the input is a terminal, the player SHALL read keys without echo and without waiting for
   a line.
2. `q` and `Q` SHALL quit with exit code 0; Ctrl+C SHALL quit with exit code 130. Esc and the
   sequences that begin with it (arrow keys) SHALL do nothing.
3. When the input is not a terminal, the player SHALL not read it and SHALL be stopped by
   signals only.
4. Other keys SHALL do nothing and SHALL NOT be echoed.

## R5. Resize

1. The size of the terminal SHALL be read at every frame.
2. WHEN it changes, the city SHALL be told the new layout before the frame is updated, the
   screen SHALL be cleared once, and the replay SHALL go on without a jump in time.
3. A screen smaller than 40 by 14 SHALL show the one-line message and the replay SHALL go on.
4. A test SHALL run a replay whose size changes, including to a tiny size and back, without a
   panic and with the right size of picture at every frame.

## R6. Colour

1. `--color auto|truecolor|256|16|none` SHALL be accepted; `auto` is the default.
2. `auto` SHALL pick the best mode the terminal supports (`COLORTERM`, `TERM`, Windows Terminal),
   and none when `NO_COLOR` is set to a non-empty value.
3. With none, the player SHALL draw with runes only, and SHALL still use the alternate screen.
4. On Windows, the player SHALL turn on virtual terminal processing for the output and put the
   mode back afterwards. Consoles that cannot do it SHALL get a clear message and exit code 1.

## R7. Loading

1. While the history is read, and the output is a terminal, the command SHALL show one line on
   the error output saying so, and SHALL erase it when done.
2. When reading fails, the error SHALL be written as a normal error (as now), with the exit code
   of the main command, and the terminal SHALL be untouched.

## R8. Quality

1. The loop SHALL take the time from a clock that tests can replace, so that tests do not sleep.
2. The cost of a frame (update, render, encode, write) SHALL stay under a quarter of the period at
   12 frames per second on 200 by 60. A benchmark already measures it.
3. One new third-party dependency is allowed for raw mode and terminal size
   (`golang.org/x/term`), with its version pinned; on Windows `golang.org/x/sys` comes with it.
4. The binary SHALL still build with `CGO_ENABLED=0` for macOS, Linux and Windows.
