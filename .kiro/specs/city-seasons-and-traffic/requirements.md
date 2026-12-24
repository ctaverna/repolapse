# Requirements: seasons and traffic in the city

The skyline scene already follows the time of day of the commits. Two things in the picture say
nothing yet: the seasons only move sunrise and sunset, and five cars drive in circles. This spec
makes the passing of time visible and makes the traffic mean something.

## R1. Seasons

1. The scene has a season state taken from the date of the commit on show: the day of the year,
   northern hemisphere.
2. The state moves toward that date by a bounded number of days per frame, taking the short way
   round the year, so that a jump of the date never makes the picture jump.
3. Between the buildings and the street there is an avenue: a wide lawn that takes the colour of
   the season, a narrow grey pavement behind it, and on the lawn a row of trees of different sizes
   at uneven distances. The buildings stand behind it and the street is in front of
   it, so the trees hide no floor. The avenue exists from 24 rows of height (2 rows, 3 from 30)
   and not in the plain output. The trees Their crowns are green in summer, light
   green with pink dots in spring, orange and red in autumn, and bare with snow in winter. The
   colour changes gradually between seasons.
4. The weather follows the season. Summer is clear: nothing falls and there are no clouds. Spring
   has rain, autumn leaves, winter snow. Spring, autumn and winter have clouds, the more the
   colder the season. The pieces are drawn in strong colours so that they show up against the sky.
   The amount follows how much of the season is in force, and starts only past a threshold, so the
   start of summer is clear.
5. The header shows the month name next to the date.
6. Trees and particles come from a fixed seed. The same state and frame give the same picture.
7. Nothing in the picture changes the colour of the sky, so the sky limits of the sky clock hold.

## R2. Traffic

1. There are no cars before the first commit.
2. A commit makes one car enter the street, up to a cap and only when there is room at its
   entrance.
3. The car has the colour of the author of the commit.
4. A commit that touches many files makes a truck: longer than a car.
5. A commit that adds more files than it deletes drives to the right, any other drives to the left.
   With an avenue the street has two lanes, one for each way: the near lane drives right.
6. A car crosses the screen in a fixed time, independent of the width, and leaves. Its position
   is a fraction of the street, so a resize never makes it jump.
7. Headlights are lit at night, as before.
8. Traffic is part of the state advanced by `Update`; drawing only reads it.

## R3. Scenery options

1. `--scenery` on the replay and on `snapshot` takes `all` (the default), `none`, or a list of
   `trees`, `weather` and `traffic`.
2. Without `trees` there is no avenue and the buildings stand on the street, with the rows given
   back to them.
3. Without `weather` nothing falls. Without `traffic` no vehicle is drawn; the traffic state
   still advances, so that switching it on shows the right picture.
4. The web player takes the same list in its address (`scenery=`).
5. An unknown name is an error that lists the valid ones.

## R4. Header and panels

1. The date is plain text, one row high. The header is three rows: the name and the commit count;
   the date, the clock and the size of the city; the news. The rows the large date took go to the
   towers. The plain output keeps its old geometry, so its numbers do not change.
2. `--hud` on the replay and on `snapshot` takes `all`, `none`, or a list of `board`, `calendar`
   and `summary`. The default is `board,calendar`.
3. Without `board` there is no billboard and the towers have the rows it took.
4. The summary is drawn only with `summary`. `snapshot --summary` turns it on. With the summary on,
   the last picture is held for 12 seconds so that it can be read; without it, for 3.

## R5. Calendar

1. With the `calendar` panel (on by default) there is a calendar under the header, to the left of
   the billboard. When the width allows 54 columns it is a matrix like a GitHub profile: a column
   for each week, a row for each day, Sunday on top, with the year above it. Otherwise it is a bar
   of weeks, one row high, with the year before it. On a screen too narrow or too short it is
   left out.
2. It shows one year, the year of the date on show. Each year starts again with an empty
   calendar. The days gone by are coloured by how many commits were made in them, on a scale of
   four greens taken from the busy days of the whole history; the date on show is white; the days
   to come are dark.
3. The days before the first commit of the history and after the last one are drawn off, almost
   the colour of the panel, so that a partial year shows only the part that is part of the replay.
4. The towers never rise into the calendar; without it they get its rows back.
5. Where it stands is chosen by the layout, in the first place that fits: the matrix at the top
   right, beside the header, when the billboard is not there; the matrix under the header; the bar
   under the header. The header keeps at least 44 columns.
6. The date of the calendar eases toward the date of the last commit applied, a share of the
   distance in each frame, so it fills as a sweep and not by steps. It never goes back within a
   year; a new year starts from the 1st of January.

## R6. Checks

1. Tests cover: season from a date, smooth movement round the year end, tree and particle
   colours by season, no particles in summer, determinism, car spawn rules (author colour,
   truck, direction, cap, room), car removal, resize.
2. Golden frames are rewritten and looked at.
3. The list of characters used by the drawing for the web player is up to date.
