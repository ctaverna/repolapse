# Requirements: the panel of the arcade page

Scope: a panel in the page of `repolapse arcade` to choose the view, the length, the speed, what is drawn
and the highlighted author, with no need to make the page again. The two options that are missing on the
command line for this, `--hud` and `--scenery`, are added. This is phase 7 of `.kiro/roadmap.md` and follows
`.kiro/specs/arcade/`, whose rules hold unless this document changes them.

Out of scope: choosing files or dates in the page (`--only`, `--exclude`, `--since`, `--until`), which needs the
history and the program in the browser: it is phase 8, the arcade in the web player. Also out: `--pace`,
which has no meaning where the depth is the calendar; settings kept from one page to another.

Glossary: *setting* = one of the choices of R1.2. *Part* = something drawn that can be turned off (R4).
*Default of the page* = the value a setting has from the options the page was made with.

## R1. The panel

**User story:** as a user, I want to change how the replay looks while I watch it.

1. The bar of the page SHALL have a gear button that opens and closes the panel. The panel SHALL lie over the
   picture, at its lower right, SHALL NOT change the size of the picture, and SHALL work in full screen too.
2. The panel SHALL hold, in this order: the view, the length, the speed, the highlighted author, the panels and
   the scenery (R4), and a button that puts every setting but the view back to the default of the page. The parts that the
   view on show does not have SHALL be left out.
3. A choice SHALL apply at once. It SHALL keep the place in the history, and the replay SHALL go on playing, or
   stay paused, as it was.
4. The buttons of the views and of the speed SHALL stay in the bar, and always agree with the panel.
5. Escape, a click outside and the gear button SHALL close the panel; with Escape and the button the focus SHALL
   go back to the button. In full screen the browser MAY use Escape to leave it instead.
6. Every control SHALL work from the keyboard and have a name for screen readers. The keys of the page SHALL NOT
   act while a list or a field of the panel has the focus.
7. On a window 400 pixels wide the panel SHALL fit in the page, scrolling inside itself if needed.

## R2. Length and speed

1. The length SHALL be a choice of automatic, 30, 60, 120 and 300 seconds, plus the one the page was made with when
   it is another. Automatic SHALL be the length that `--duration auto` gives.
2. In both views the replay with a length chosen in the page SHALL be the same as in a page made with that
   `--duration`: same steps, same state, same keywords.
3. The speed SHALL be 0.5x, 1x, 2x or 4x, as now.

## R3. Highlight

1. The list SHALL have "nobody" and the authors with a shaft of their own, the ones with the most commits first,
   and the person of `--highlight` if any. Names SHALL only ever be shown as text.
2. The choice SHALL have the effect of R7.2 and R7.4 of the arcade, in both views, and the person SHALL have a
   place on the walkway while they work (R7.3).
3. The shafts SHALL stay where they are when the choice changes. Commits of that person that are in the shaft of
   the other authors SHALL stay there. Only `--highlight` gives a person a shaft whenever they work; the README
   SHALL say so.
4. A page made with `--highlight` SHALL start as it does now, and "nobody" SHALL give the colours back.

## R4. What is drawn

1. The panels SHALL be:

   | Name | What it is | Views |
   |---|---|---|
   | `header` | the title at the start, the date, the commits, the number of files and their median age | both |
   | `names` | the people, and the folders under the shafts | both |
   | `words` | the keywords | both |
   | `legend` | what the colours mean | both |
   | `ticker` | the commit at the foot | both |
   | `map` | the small mine at the side | authors |

2. The scenery SHALL be:

   | Name | What it is | Views |
   |---|---|---|
   | `lights` | lights, glow and fog; off, it is the picture of a browser with no WebGL 2 | both |
   | `particles` | sparks, chips, dust and sparkles | both |

3. All SHALL be on at the start. The marks of the years and the box under the pointer SHALL NOT be parts: the first
   is the scale, the second is asked for.
4. A part that is off SHALL NOT be drawn. The state of the simulation SHALL NOT depend on the parts, so turning one
   off and on again SHALL give the picture there would have been.
5. WITHOUT WebGL 2 the switch of the lights SHALL be off and disabled, and say why.
6. `repolapse arcade` SHALL take `--hud` and `--scenery`: `all`, `none`, or a list of the names above, with the
   syntax and the messages of the replay. This replaces R1.6 of the arcade for these two options. A name that only
   the terminal has, such as `board`, SHALL be an unknown name, with the message that lists the valid ones.

## R5. The address

1. The address SHALL accept, after `#`, besides `style` and `t`: `duration` (`auto`, or 10 to 600), `speed` (`0.5`, `1`,
   `2`, `4`), `highlight` (a name in the list of R3.1, in any case, or empty for nobody), `hud` and `scenery` (as in R4.6).
   A value of any other kind SHALL be ignored, and the default of the page used.
2. A choice in the panel, or with the buttons of the views and of the speed, SHALL be written in the address, with no new
   entry in the history of the browser. A setting equal to the default of the page SHALL NOT be written. `t` SHALL be
   removed at the first choice, as it names a place and not a setting.
3. WHEN the browser refuses to change the address, the choice SHALL apply all the same.
4. With `t` and `duration` together, `t` SHALL be a second of the show with that length.

## R6. A cleaner picture that fits the window

**User story:** as a user on a laptop, I want to see the picture and its controls together, without scrolling.

1. The note with the name of a file that was changed again after a long time, at the top of the sediments, SHALL be
   removed. The block SHALL still rise and warm.
2. Out of full screen, the picture, the bar and the text under it SHALL all be in the window, with no scrolling: WHEN the
   window is not high enough the picture SHALL get smaller, in the ratio 16:9 and centred, with the bar and the text as wide
   as it is or wider. It SHALL NOT be wider than now.
3. The picture SHALL NOT get narrower than 480 pixels, or than the window when that is narrower: below that the page
   scrolls, as now.
4. The size SHALL follow the window when it changes, and the text when it changes with the view, with no jump while
   playing. Full screen SHALL NOT change.

## R7. Quality

1. The page SHALL still be one file that makes no request, with the same policy, and under 1 MB for every history of the
   gallery. It SHALL be at most 60 KB larger than before.
2. With no choice made, both views SHALL play as before this change: same steps, same state, same keywords.
3. A choice SHALL be on screen in less than half a second on the histories of the gallery, on a recent laptop.
4. Tests in Go SHALL cover the two new options and the new data, with the golden file. Tests in Node SHALL cover R2.2, R4.4,
   R7.2 and the reading and writing of the address, with hostile values.
5. The test in a browser SHALL open the panel, change every setting in both views, reload the page from the address
   it left, and find the same settings, no error and no request. It SHALL check R6.2 at 1440x780, 1280x650 and 1024x600.
6. The README and the help SHALL describe the panel, the options and the address. `docs/algorithms.md` SHALL say where the
   keywords are chosen.
