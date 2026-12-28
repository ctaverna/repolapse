# Requirements: saving the arcade

Scope: `repolapse arcade -o FILE` with `.mp4`, `.gif` and `.png`, besides the page. The program makes the page as
it does now, plays it in a browser of the machine that shows no window, and takes the pictures one by one. This is phase
6 of `.kiro/roadmap.md`. The rules of `.kiro/specs/arcade/`, `.kiro/specs/arcade-panel/` and
`.kiro/specs/recording/` hold unless this document changes them.

Out of scope: a button in the page that records; Firefox and Safari as the browser that makes the file (they still play the
page); sound; other formats (WebM, WebP); the choice of the size and of the
rate, left for later; the arcade in the web player (phase 8).

Glossary: *browser* = Google Chrome, Chromium or Microsoft Edge. *Step* = 1/60 of a second of the show. *Show* = what the
page plays from the title to the end of the view: the whole section for the authors, the last change in its shaft for the
sediments.

## R1. The command

**User story:** as a user, I want to save what I am watching by adding one option, as in the terminal.

1. WITH `-o FILE` ending in `.mp4`, `.gif` or `.png`, in any case, `repolapse arcade` SHALL write that file and SHALL NOT
   open anything. `.html` and `.htm` SHALL work as now. Any other extension, and `-o -`, SHALL be
   refused with exit status 2 and a message that lists the five.
2. `--style`, `--duration`, `--highlight`, `--hud`, `--scenery` and the options that choose the part of the history SHALL
   have in the file the effect they have in the page.
3. There SHALL be two new options. Given where they have no effect they SHALL be refused with exit status 2, before the
   history is read, with a message that says where they work:

   | Option | Works with | Values |
   |---|---|---|
   | `--at DATE` | `.png` | R4 |
   | `--browser FILE` | `.mp4`, `.gif`, `.png` | R5 |

## R2. Size, rate and length

1. They SHALL be fixed for each format:

   | | `.mp4` | `.gif` | `.png` |
   |---|---|---|---|
   | size | 1920x1080 | 576x324 | 1920x1080 |
   | frames a second | 30 | 8 | |
   | longest `--duration auto`, without title and end | no limit | 15 seconds | |

2. There SHALL be no `--size` and no `--fps` in this version: they SHALL stay unknown options of `arcade`, with exit status 2.
   The code SHALL hold size and rate in one place for each format, so that they can become options later.
3. A frame SHALL come after a whole number of steps. As 8 does not divide 60, the number SHALL vary by one, so that the error
   does not add up.
4. A number given with `--duration` SHALL be used as it is, for a GIF too. WHEN the length of a GIF is cut, one line SHALL
   say so and name `--duration`, as in the terminal.

## R3. A video or an animated image

**User story:** as a user, I want the file to hold the whole show, smooth even if my machine is slow.

1. The file SHALL hold the show from the first step to its end, at speed 1x, then the last picture for 2 seconds. It SHALL NOT
   start again from the beginning, but for the loop of a GIF.
2. No frame SHALL be skipped or repeated because the machine is slow.
3. The frames SHALL hold the picture and its text only: no bar, no panel, no box under the pointer.
4. The text SHALL be drawn at the size of the file, not enlarged from a smaller one.
5. The last picture of a file SHALL hold no name and no word that is half faded, but for a picture with `--at`.
6. An MP4 SHALL be made by ffmpeg and a GIF by the program, as R4 and R5 of the recording say, but for the quality of the MP4:
   `-crf 23` here, while `terminal` keeps 20.

## R4. One picture

1. WITHOUT `--at` the picture SHALL be the end of the show: the whole section, or the sediments at the last change. At the end
   of the show the number of files SHALL be the one of the last commit, in a file saved and in the page.
2. WITH `--at DATE` (`YYYY-MM-DD`, in UTC) it SHALL be the view when the show reaches the interval that holds that day, with
   people at work and words as while playing. A date before the first commit SHALL give the first interval. A date after the
   last commit SHALL give exit status 1 and a message with the last date; a text that is not a date, exit status 2.
3. The program SHALL reach that point without drawing the frames before it. The order of the blocks of the sediments MAY
   differ from the one reached by playing from the start (R8.4 of the arcade).

## R5. The browser

**User story:** as a user, I want it to use the browser I have, and to tell me what to do when I have none.

1. The program SHALL look for Google Chrome, Chromium and Microsoft Edge, in this order, in the usual places of the system and in
   `PATH`. `--browser FILE` SHALL name the one to use instead. Nothing SHALL be downloaded.
2. WHEN there is none, the command SHALL stop before reading the history, with exit status 127, and say what is missing, how to
   name one with `--browser`, and that `.html` needs none. WHEN ffmpeg is missing too, the message about the browser SHALL
   come first.
3. The browser SHALL run with no window and with a profile of its own, new and removed at the end. It SHALL NOT read or
   change the profile of the user, and SHALL work while the browser of the user is open.
4. The program SHALL talk to the browser through pipes that only the two have. It SHALL NOT open a network port.
5. The browser SHALL open only the page the program made. The sandbox of the browser SHALL stay on.
6. WHEN the browser does not start, stops, or does not answer for 60 seconds, the command SHALL say so with the last lines of
   its messages, cleaned as those of ffmpeg are, and exit with status 1.
7. WHEN the machine has no graphics card that the browser can use, the lights SHALL be drawn by the processor, and one line SHALL
   say that it is slower. WHEN they cannot be drawn at all and `--scenery` asks for them, the file SHALL have the plain picture
   and one line SHALL say so.

## R6. Files, progress and interruption

1. R6 of the recording SHALL hold: temporary name, existing file, folder that is missing, progress, final line, exit status 130.
2. An error or Ctrl+C SHALL end the command within a second, also while the page works, and SHALL also leave no browser running, and none of the temporary files: the page and the profile. They
   SHALL be in a folder that only the user can read.
3. The help and `docs/arcade.md` SHALL say that names of authors and files and subjects of commits are in the pictures,
   and that a history written with `export --anonymize` can be used instead.

## R7. The same file every time

1. The state of the show at each frame SHALL depend on the history, the options and the version alone.
2. On one machine, with one version of the browser, two runs SHALL give the same frames. Between machines pixels MAY differ: they
   depend on the graphics card and on the browser. The documents SHALL say so.
3. No test SHALL compare pixels with a picture saved in the repository.

## R8. Quality

1. The pages of `arcade -o FILE.html` SHALL be at most 3 KB larger than before, make no request and keep their policy.
2. There SHALL be no new Go dependency. The web build SHALL NOT contain the code that drives the browser.
3. On a recent laptop with a graphics card an MP4 of 80 seconds with the defaults SHALL take at most 5 minutes, a GIF with
   the defaults 30 seconds, and a picture 10 seconds. Memory SHALL NOT grow with the length.
4. Tests in Go SHALL cover, with a stand-in for the browser: the options and their messages; a missing browser; one that
   does not start, stops half way, does not answer, or sends what is not expected; Ctrl+C at each stage; the clean up of
   R6.2; the steps of each frame at 30 and at 8 frames a second.
5. Tests in Node SHALL cover: the page stands still between two frames; the same state after the same steps with and without
   drawing.
6. A test with a real browser SHALL write the three formats in both views from a small history, and check the size, the
   number of frames, that a frame is not of one colour, that two runs give the same GIF, and that no process and no file is
   left. It SHALL be skipped with a message without a browser, and SHALL run in the CI on Linux.
7. A real run SHALL be tried on macOS, Linux and Windows before the release. What was not tried SHALL be written in the
   pull request.
8. README, `docs/arcade.md`, the help and the roadmap SHALL describe the formats, the browser needed, the time and the weight.
