# Requirements: command tree

Scope: the commands and options of `repolapse`, put in order before a second way to draw a history is
added (`.kiro/specs/arcade/`). The replay in the terminal gets a name, and writing a file becomes an
option of the command that draws, not a command of its own. No picture changes.

Out of scope: `arcade` itself; new formats but PNG; the web player and its link parameters; names for the
sizes other than those that exist; compatibility with the commands that are removed.

Glossary: *drawing command* = a command that shows a history (`terminal`, later `arcade`). *Output* =
the file of `-o`. *Final picture* = the one that stays when the replay ends.

## R1. The rule

**User story:** as a user, I want to guess the command without reading the manual.

1. A drawing command SHALL choose how a history is drawn; `--style` SHALL choose among the styles of that
   command only; `-o FILE` SHALL save what would be shown, in the format given by the extension.
2. The commands SHALL be `terminal`, `export` and `stats`, and `help`. `arcade` will be added by its own spec.
3. `repolapse [options] REPO` SHALL be the same as `repolapse terminal [options] REPO`, with every option,
   `-o` included.
4. `record` and `snapshot` SHALL be removed, with no alias: R3 and R4 take their place.
5. A folder with the name of a command SHALL be given as a path (`./terminal`), as today for `export`.
   The help SHALL say so.

## R2. `terminal`

1. WITHOUT `-o` it SHALL play the replay, or print it as text with `--plain` or when the standard output
   is not a terminal, exactly as `repolapse REPO` does today, byte for byte.
2. It SHALL take the options of the replay of today, plus `-o`, `--size`, `--font` and `--at`.

## R3. A video or an animated image

**User story:** as a user, I want to save what I am watching by adding one option.

1. WITH `-o FILE` ending in `.mp4` or `.gif` the command SHALL do what `record` did, as
   `.kiro/specs/recording/requirements.md` says: sizes, rates, limits, length of a GIF, messages, exit
   statuses, temporary file and interruption. The bytes of a GIF SHALL be the same as those of `record`.
2. `FILE` ending in anything but `.mp4`, `.gif` or `.png`, in any case, and `-o -`, SHALL be refused with
   exit status 2 and a message that lists the three. `.html` SHALL get the same answer.

## R4. One picture

**User story:** as a user, I want a picture of a history to put in a document.

1. WITH `-o FILE` ending in `.png` the command SHALL write one picture, drawn as a frame of the video is.
2. WITHOUT `--at` it SHALL be the final picture. WHEN `--hud` is not given, the summary SHALL be on it.
3. WITH `--at DATE` (`YYYY-MM-DD`) it SHALL be the first frame that shows a commit of that date or later. A
   date after the last commit SHALL give exit status 1 and a message with the last date; a text that is
   not a date, exit status 2.
4. `--size` SHALL take the values it takes for a GIF, with 1920x1080 as the default. `--font` SHALL work
   as for a video.
5. `--fps`, `--duration` and `--pace` SHALL be accepted: they decide the frames, and the picture is one
   of them. The defaults of an MP4 SHALL be used.
6. The same input, options and version SHALL give the same pixels on every system.
7. R6 of the recording spec (temporary name, existing file, folder that is missing, Ctrl+C, final line)
   SHALL hold for a PNG too.

## R5. Options that do not apply

**User story:** as a user, I want to be told when an option does nothing.

1. An option given where it has no effect SHALL be refused with exit status 2, before the history is
   read, with one message that names the option and says where it works:
   - `--size` and `--font` without `-o`;
   - `--at` without `-o FILE.png`;
   - `--color` and `--plain` with `-o`.
2. `--size` SHALL always be in pixels. The size in characters that `snapshot` had goes away with it.

## R6. All the commands alike

1. Every command SHALL take its options before, between and after the other arguments. Today `stats`
   takes them only before.
2. `--since`, `--until`, `--only`, `--exclude` and `--clone-timeout` SHALL be in every command that reads
   a history, with the same text.
3. Every command SHALL call its argument `REPO`, and say that it is a folder, an `https://` address or a
   history file.

## R7. Help

**User story:** as a user, I want the help to fit in a screen and tell me where to go next.

1. `repolapse -h`, `repolapse --help` and `repolapse help` SHALL print at most 24 lines: the usage, the
   commands with one line each, four examples, and how to see the options of a command.
2. `repolapse COMMAND -h` and `repolapse help COMMAND` SHALL print the options of the command in groups,
   in this order: which part of the history, how it is drawn, how it is saved, other. Long options SHALL
   be written with two dashes.
3. Help that was asked for SHALL go to the standard output with exit status 0. After a mistake it SHALL
   go to the standard error with exit status 2, and be the usage line and the way to the help, not all
   the options.
4. The help of a drawing command SHALL say that names of authors and files are in what `-o` writes, and
   name `export --anonymize`.

## R8. Quality

1. `--plain` and the replay SHALL be unchanged, and the tests that hold their output SHALL pass without
   a change.
2. The tests of `record` SHALL be kept, with the new command line. Those of `snapshot` SHALL be moved to
   the PNG or, where they check colours of a terminal, to the packages that make them.
3. New tests SHALL cover: each pair of R5; `repolapse ARGS` against `repolapse terminal ARGS`; a PNG
   decoded and compared with the frame of the replay; `--at` on a day with and without commits, before
   the first and after the last; the PNG twice; a failed write; options after the argument for every
   command; the help of every command and its exit status.
4. No dependency SHALL be added: PNG is in the standard library.
5. README, `docs/`, `.github/CONTRIBUTING.md` and the form for bugs SHALL use the new commands. The
   specs of finished work SHALL stay as they are; the recording spec SHALL get one line that points
   here.
