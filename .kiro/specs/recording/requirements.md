# Requirements: recording

Note: `repolapse record` is now `repolapse terminal -o`; see `.kiro/specs/command-tree/`.

Scope: `repolapse record` writes a replay to a video (MP4) or an animated image (GIF). The program
turns its own grid of characters into pixels; it does not record a terminal. This is phase 3 of
`.kiro/roadmap.md`.

Out of scope: recording in the web player; asciicast files; sound; other formats (WebM, ProRes);
colour emoji; joining characters into shaped text (Arabic and Indic scripts are drawn letter by letter,
left to right, as the grid holds them).

Glossary: *cell* = one character position of the grid. *Drawn symbol* = a block or line character
that is painted as rectangles. *Built-in font* = Go Mono. *Hold* = the frames after the
replay in which the last picture stays.

## R1. The command

**User story:** as a user, I want one command that turns a history into a file I can share.

1. `repolapse record [options] -o FILE REPO` SHALL write the replay of `REPO` (a folder, an
   `https://` address or a history file) to `FILE`.
2. The extension of `FILE`, in any case, SHALL choose the format: `.mp4` or `.gif`. A missing `-o`,
   `-o -`, or any other extension SHALL be refused with exit status 2.
3. The command SHALL take the options that choose what is replayed and how it looks, with the meaning
   they have for the replay: `--since`, `--until`, `--only`, `--exclude`, `--pace`, `--duration`,
   `--style`, `--scenery`, `--hud`, `--highlight`, `--clone-timeout`. It SHALL NOT take `--color`
   or `--plain`: the file always has full colours.
4. The file SHALL hold the frames of the replay and of the hold, each of them once and in order: what
   the web player shows for the same history, options and grid. No frame SHALL be dropped, however
   slow the machine is.
5. The same input, options and version SHALL give the same pixels on every system. A GIF SHALL be the
   same byte for byte; an MP4 depends on the version of ffmpeg.

## R2. Size and rate

**User story:** as a user, I want a file that suits where I publish it, without computing cells.

1. `--size` SHALL take `WxH` in pixels, or a name: `1080p` (1920x1080), `720p` (1280x720), `square`
   (1080x1080), `vertical` (1080x1920). The default SHALL be `1080p` for MP4 and 800x448 for GIF.
2. The size of the cells SHALL follow from the size of the picture: the height is the shorter side
   divided by 45, rounded down to an even number and never below 16, and the width is half of it. So
   1080p gives 160x45 cells, `square` 90x45, `vertical` 90x80, and the default GIF 100x28.
3. WHEN the picture is not a whole number of cells, the grid SHALL be centred and the margin black. The
   file SHALL have exactly the size asked for.
4. A size that gives fewer than 80x24 cells (640x384 is the smallest), a side above 3840, or, for MP4,
   an odd side SHALL be refused with exit status 2 and a message that says the limit.
5. `--fps` SHALL default to 24 for MP4 and 12 for GIF, and take 1 to 60 for MP4 and 1 to 50 for GIF. The
   delays of a GIF are in hundredths of a second: they SHALL be rounded so that the error does not
   add up over the replay.
6. `--duration auto` SHALL give the length of the replay, and for GIF at most 20 seconds, since a GIF
   grows by 0.2 to 0.3 MB a second. A number of seconds SHALL be used as it is, for both.

## R3. The picture

**User story:** as a user, I want the file to look like the replay, sharp and with aligned blocks.

1. The drawn symbols SHALL be the ones of the web player, with the same shapes, in whole
   pixels, so that neighbouring cells meet exactly.
2. Every other character SHALL be drawn with the built-in font, centred in its cell, or in its two
   cells for a wide character. Nothing SHALL be drawn outside them.
3. Every symbol that the program itself writes SHALL be drawn: `▶` is not in the built-in font and
   SHALL be a drawn symbol. A test SHALL fail when a scene writes a symbol that cannot be drawn.
4. `--font FILE` SHALL name a TrueType or OpenType file (`.ttf`, `.otf`, `.ttc`), used for the
   characters that the built-in font does not have, such as Chinese, Japanese and Korean. A file that
   cannot be read or is not a font SHALL give exit status 1 before the history is read.
5. A character that no font has SHALL be drawn as an empty box of the width of its cells. WHEN this
   happens, one line at the end SHALL say how many different characters were missing and name `--font`.
6. The program SHALL NOT look for fonts on the system: the result would change with the machine.

## R4. MP4

**User story:** as a user, I want a video that every player and site accepts.

1. The video SHALL be H.264 with 4:2:0 colour, constant rate, tagged and converted as BT.709, with
   the index at the start of the file and no sound.
2. The program SHALL run the `ffmpeg` found in `PATH`, with the frames on its standard input, without a
   shell. It SHALL NOT download it.
3. WHEN ffmpeg is missing, or does not have the `libx264` encoder, the command SHALL stop before
   reading the history, with exit status 127, and a message that says what is missing, how to install it on the
   system in use, and that `.gif` needs nothing.
4. WHEN ffmpeg fails, the command SHALL show the last lines of its messages and exit with status 1.
5. There SHALL be no option for the quality in this version. The constant rate factor is 20.

## R5. GIF

1. The GIF SHALL be written by the program, with no external tool, and SHALL loop for ever.
2. A frame SHALL hold only the rectangle that changed, with the pixels that did not change
   transparent. Frames equal to the one before SHALL lengthen its delay.
3. A frame with at most 255 changed colours SHALL keep them exactly. Otherwise its colours SHALL be
   reduced to 255 for that frame, with no visible banding of the sky (review point 1). A pixel that did not change
   SHALL keep the colour it was given before.
4. Frames SHALL be written as they are made: memory SHALL NOT grow with the length of the replay.

## R6. Files, progress and interruption

1. The file SHALL be written under a temporary name in the folder of `FILE` and renamed when complete.
   An error or Ctrl+C SHALL leave no partial file, no running ffmpeg, and an existing `FILE` as it was.
2. An existing `FILE` SHALL be replaced, as `export` does. A `FILE` that is a folder, or in a folder that
   does not exist, SHALL be refused before the history is read.
3. WHEN the standard error is a terminal, it SHALL show the progress on one line (percentage). At the end one line SHALL give
   the file, its size in pixels, its length and its weight. The standard output SHALL stay empty.
4. Ctrl+C SHALL give exit status 130.
5. The names of authors and files are in the pictures. The help and the README SHALL say so, and that a file
   made with `export --anonymize` can be recorded instead.

## R7. Quality

1. The commands that exist SHALL behave as before, and the web build SHALL NOT contain the font.
2. The only new direct dependency SHALL be `golang.org/x/image`. The licence of the built-in font and
   of the libraries SHALL be in the release archives.
3. Recording at 1080p SHALL spend less time in drawing than in encoding, on the largest saved history.
4. Tests SHALL cover: the shapes and their borders; one golden frame for each style; the symbols of R3.3; the
   sizes and limits of R2; the total of the GIF delays; a GIF decoded by the standard library and
   compared with the frames; the reduction of colours; the errors and exit codes; the clean up of R6.1; a fuzz
   test of `--size`; hostile names and font files. The tests of MP4 SHALL be skipped when ffmpeg is missing, and the calls to
   ffmpeg SHALL also be tested with a stand-in program.
5. The README and the help text SHALL describe the command.
