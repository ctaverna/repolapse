# Requirements: territory map

A second way to show a history, next to the city that grows. Each group of files of the plan is a
territory on a map. Each file is a tile of that territory, coloured by the author who touched it
last. The map starts small in the middle of the screen, grows, then fills almost the whole screen
and pulls back as the repository keeps growing, as the city does.

Everything is drawn in a grid of terminal cells. A cell holds either a half block (`▀`) with two
colours, so that it shows two square pixels one above the other, or one character of text. There
are no other shapes.

The scene has two shapes, two styles on the command line: `treemap` (the `blocks` shape), tiles
packed in rectangles, and `petri` (the `colony` shape), tiles that grow from a seed into an
irregular patch, like a colony of bacteria in a dish. Both share the state, the metrics, the
zoom and the labels; only where a tile goes and how its edge is drawn differ.

## R1. Style selection

1. `--style` on the replay (with or without `--plain`) and on `snapshot` takes `skyline` (the
   default), `treemap` or `petri`. `treemap` is the `blocks` shape, `petri` the `colony` shape.
2. The web player takes the same value in its address (`style=`), as it already reads it.
3. An unknown style is an error that lists the valid ones.
4. `--scenery` works for every style, with the same rules: `all` (the default), `none`, or a list
   of the style's own names; a name the style does not have is an error that lists the valid
   ones. skyline: `trees`, `weather`, `traffic`. treemap: `gaps` (the space between tiles, only
   while tiles are 3 pixels or more),
   `flash`, `fade`. petri: `motion` (forces, current and glide), `life` (the ripple, the halo and
   the breathing rim, R5.5 and R5.8), `flash`, `fade`. Without `flash` a touched tile does not
   light up; the dark red of a deleted file stays, as it is data. Without `fade` a tile keeps its
   author's colour however old.
5. `--hud` is the same for every style: `all`, `none`, or a list of `header`, `board`,
   `calendar`, `ticker` and `summary`; the default is all but `summary`. For the skyline,
   `header` is the three rows of the header (without it the towers have them) and `ticker` the
   last row (without it the street is a row lower). The old `details` is gone. The plain output
   keeps its geometry whatever the panels.
6. The names are parsed by one function (`scene.ParseList`); the web player builds its switches
   from the style's scenery names and the panel names (`webapi.Switches`).

## R2. Territories and tiles

1. The territories are the groups of the plan (`plan.Build`), so they are fixed for the whole
   replay and keep their names.
2. A territory appears with its first file and disappears when its last file is deleted.
3. Each file is one tile. Its colour is the colour of the author of the last commit that added or
   changed it, the same author colours the city uses.
4. With the `fade` scenery (on by default) a tile turns grey as time passes since it was last
   touched, mostly grey after a year. The time is history time (days between commit dates), so
   the fade means the same at any replay speed.
5. A tile added in the last frames flashes toward white; a tile changed flashes less. The flash
   lasts a fixed time (0.4 s).
6. A deleted file leaves its tile dark red for 0.4 s, then the tile is gone. When its territory
   has no room for it, it goes at once.
7. A territory that groups several sibling folders is labelled, as the city's buildings are,
   after the biggest of them at the moment, with a `+` when there are others (`flatpages+`); the
   name changes only when another folder is clearly bigger. When two other territories have the
   same label (two `src`), each shows the last two parts of its name in the plan. On a bar too
   narrow for name and count, the whole name is kept and the count left out; a name too long even
   alone is cut with an ellipsis. The plain output keeps the names of the plan.

## R3. Vitality

1. Each territory has a vitality: the touches of its files (an add, a change or a delete counts
   one) summed with an exponential decay over history time, with a half-life of 30 days.
2. The value is shown on a scale fixed from the whole history: the 95th percentile of the
   vitality of all territories over all commits is full vitality.
3. In the `blocks` shape the label bar of a territory takes a tint of its main recent author,
   stronger with vitality.
4. In the `colony` shape vitality drives the edge (R5.4).

## R4. Map, zoom and labels (both shapes)

1. Row 0 is the header (R6). All the other rows are the map; there is no legend and no margin
   beyond what the growth needs.
2. At the start the map is small, centred, as large as its tiles need. It grows with the files.
3. A tile is a square of 4 pixels a side to begin with. When the map would take more than 90% of
   the screen, or a territory would have no room for its tiles, the tile gets smaller, each step
   about half the area of the one before or less: 4 by 4 with a gap, 3 by 3 with a gap, 3 by 3,
   2 by 2, 2 by 1, 1 by 1. Past 1 pixel, a pixel stands for 2, 4, 8, ... files. The scale only
   ever gets smaller, as the city's camera only pulls back.
4. The size of the map on screen eases toward the size it needs, a share of the distance in each
   frame. A change of scale is seen as the map shrinking and growing again. No text says that the
   scale changed.
5. Each territory shows its name and its number of files on a whole row of cells inside it. When
   the territory is too narrow it shows only the name, else only the number, else nothing.
6. The positions of the territories follow a fixed order (the order of the plan) so that a
   territory never jumps to the other side of the map.
7. A change of terminal size gives the right picture at once: the map is laid out again for the
   new size, without easing.

## R5. Colony shape

1. Tiles live on a plane where each file is one site. The plane holds 3 sites for each file of
   the most files the history has at once. Only the ellipse that fits the plane (the dish) is
   used: nothing grows or moves outside it, and a colony whose centre is past 55% of the dish is
   drawn back toward the middle, up to 0.8 at the edge, so that a mature map is round and no
   colony presses flat against a wall. The seed of each territory is placed once, before the
   replay, from the mean size of each territory over the history, so that the arrangement is
   fixed and a peak of a few commits does not spread the colonies apart.
2. A new file takes a free site next to its colony. The site is the one with the lowest score:
   the distance from the seed, bent by a smooth noise (bumps of about 5 sites) and roughened by a
   fine noise, both with a fixed seed. The patch grows in lobes. Two colonies never touch: one
   empty site stays between them. A colony with no free site next to it starts again on the
   nearest free site to its seed.
3. A commit's deletions are applied before its additions. A new file takes the site of a file of
   the same colony deleted a moment ago, if there is one, so that moved files keep the colony's
   shape. A deleted file frees its site when its dark tile goes; free sites inside a colony are
   taken first, being nearest the seed.
4. A file that finds no site (the plane is full for a moment) waits and gets one when sites are
   freed.
5. A colony with vitality has a bright rim on its edge sites, brighter with vitality, and its rim
   breathes slowly (time-based, the same at any frame rate). A colony with no vitality has no rim.
6. The view is the box around the living sites, with a margin of 2 sites, scaled into the screen
   at any number of pixels per site up to 4, so that the pull-back is smooth and not by steps. The
   scale only shrinks while the replay runs; the centre eases toward the centre of the box. A
   pixel that stands for several sites takes the colour of the living site touched last among
   them.
7. A colony wide enough for its label has it on the cell row through its centre, on a dark bar.
   A smaller one has it outside, on the background with no bar, under the colony or else over it.
   The largest colonies are labelled first; a label never goes over another.
8. The colonies move while they live. The plane ripples: each pixel looks at a site moved by a
   smooth noise that drifts with time, a little in a still colony and more in one with vitality,
   so that the edges wobble. Around a colony with vitality, specks of its colour come and go on
   the empty sites next to it, more with vitality. Both are drawing only, time-based, and the same
   for the same frame. Below one pixel per site there is no ripple and no halo. Where two colonies
   meet on screen a dark line of one pixel is left between them.
9. Colonies whose files change in the same commits pull each other. Each commit of 2 to 8
   territories ties each pair of them by 1/(n-1); ties are halved every 60 days of history. Every
   0.2 s a colony moves one site along the sum of its forces. A colony tied to it by at least 35%
   of its strongest tie pulls it, by its share of that tie times `v/(v+3)` (a faded tie pulls
   little), until their centres are 1.6 times the sum of their radii apart. Every colony within
   2.2 times the sum of their radii pushes it away, up to 0.9 at contact and less the more they
   are tied: colonies that stop changing together drift apart again, and the map does not settle
   in a heap in the middle. Quiet colonies (low vitality) push and are pushed harder (+0.8) and
   farther (+1.5 times the sum of the radii). The centre of the work, the centres of the colonies
   weighted by their vitality, draws a colony by 0.45 times its vitality and sends it away by
   0.35 times its quiet. A busy colony's force also strays by up to 0.5 times its vitality, by a
   noise of time per colony that changes every 3 s, so that it never quite settles. A move keeps 3 empty sites
   from other colonies (growth keeps 2), so colonies drawn together stay apart. A colony that is
   blocked slides sideways, keeping to the same side, to go round what is in the way. Its seed
   moves with it. A colony that moved is drawn where it was and glides, at an even pace, to
   where it is by the next move, so the motion is smooth and not by steps of a site.
10. A current stirs the dish so that it never settles into one shape. The whole dish turns,
    one way and then the other, by up to 0.45, as a noise of time says (about every 8 s). Two
    eddies wander over the dish on slow paths, turning the colonies within half the dish of them
    in opposite senses, by up to 0.7, and breathing every 9 s: now drawing them in, now throwing
    them out. A busy colony feels all of the current, a quiet one 40% of it. The current is part
    of the force of R5.9, time-based, the same for the same frame.

## R6. Header, panels and summary

1. The header is one row: the name, the date, `commit i/n`, the number of files, and on the right
   the authors seen so far with a `■` in their colour, as many as fit.
2. With `board` and `calendar`, the city's billboard of the busiest authors and its calendar of
   the year stand in a strip under the header, the calendar on the left (a matrix, or a bar of
   weeks when narrow), the billboard on the right; the map takes the rows below. The billboard
   has as many authors in every style (`scene.BoardSize`): 3 on a small screen, one more for
   each 5 rows past 25, up to 8. The plain output of the city keeps its old billboard. With the billboard the header does not list the
   authors. When the map would keep fewer than 8 rows the panels are left out.
3. With `summary`, the last picture is held with the same summary the city shows, for the same
   time.

## R7. Determinism and outputs

1. The state is advanced by `Update` only; drawing reads it. The same history, size, style and
   step give the same picture, whether the steps were played or jumped to.
2. `--plain` with a territory style prints, for every frame, `FRAME` as now, `TILE <pixels>` or
   `TILE 1/<files-per-pixel>`, and one `TERRITORY <name>\t<files>\t<vitality 0-100>` line per
   living territory. The summary is the same as the city's.
3. The web player draws the new styles with the cells it already handles; the list of characters
   used by the drawing is up to date.
4. The options panel of the web player shows the switches of the chosen style
   (`webapi.Switches`).

## R8. Checks

1. Tests cover: territory birth and death, tile colour and fade, flash, deleted tile, vitality
   and its scale, scale changes only getting smaller, easing and snap on resize, label fallback,
   colony edge growth, colonies never touching, free site reuse, downsampling, determinism with
   jumps, plain output, option errors.
2. Golden frames for both shapes are written and looked at.
3. The skyline's output does not change: its golden frames and plain output stay the same.
