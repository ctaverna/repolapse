# Requirements: path filters and author highlight

Scope: two ways to show only what matters to the viewer. (1) `--exclude` and `--only` leave files
out of the replay, or replay a single folder. (2) `--highlight NAME` keeps one author's colour and
turns the others grey. Both are available as CLI flags and as web link parameters, and the filters
also apply to `export`, `stats` and `snapshot`. This is phase 1 of `.kiro/roadmap.md`.

Out of scope: filtering by author, by date (`--since` and `--until` already exist) or by commit
message; ignore files such as `.gitignore`; recording the filter in a history file; a
highlight marker for terminals without colour.

Glossary: *pattern* = one `--exclude` or `--only` value. *Selected* = a path that the filters keep.
*Filtered history* = the history left after the filters, before the plan is built.

## R1. Pattern syntax

**User story:** as a user, I want to write patterns that look like the ones I know from `.gitignore`.

1. Paths SHALL be matched as Git gives them: `/` separated, relative to the repository root.
2. A pattern SHALL be made of segments separated by `/`. Inside a segment, `*` SHALL match any run
   of characters but `/`, `?` one character but `/`, and `[abc]` and `[a-z]` one character of a set,
   as `path.Match` does. `[^abc]` and `[!abc]` SHALL both match one character that is not in the set.
   A backslash SHALL escape the next character.
3. A segment `**` SHALL match zero or more directories.
4. A pattern with no `/` SHALL match a file or a directory of that name at any depth
   (`vendor`, `*.pb.go`). A pattern with a `/` SHALL be anchored at the repository root
   (`src/gen`, `**/testdata`). A leading `/` SHALL be allowed and means the same as no leading `/`
   on a pattern that has another `/`; on a pattern with no other `/` (`/vendor`) it anchors it.
   A trailing `/` SHALL NOT anchor a pattern: it means that only a directory matches (`vendor/` at
   any depth, `src/gen/` from the root).
5. WHEN a pattern matches a directory, it SHALL match every path under it.
6. Matching SHALL be case sensitive on every platform.
7. An empty pattern, a pattern with an unclosed `[`, a pattern that ends in an unescaped
   backslash, a pattern with nothing between two `/`, or a pattern of more than 32 segments SHALL
   be refused with one message that names the pattern.
8. No third-party dependency SHALL be added for matching.

## R2. Path filters

**User story:** as a user, I want to leave out vendored or generated files, or replay one folder.

1. `--exclude PATTERN` and `--only PATTERN` SHALL each be allowed more than once.
2. A path SHALL be selected WHEN it matches at least one `--only` pattern, or no `--only` is given,
   AND it matches no `--exclude` pattern. `--exclude` SHALL win over `--only`.
3. The filters SHALL be applied to every change and to the initial file set, before the plan, the
   schedule, the colours and the counts are built. The city SHALL be laid out on the selected files
   only.
4. WHEN a filter is given, a commit with no selected change SHALL be dropped from the replay. This
   includes a commit that had no changes before the filters, as most merges. Without a filter such
   a commit SHALL be kept as it is today.
5. Counts, authors, first and last date, the summary and the colours of authors SHALL follow the
   filtered history. WHEN a filter is given, the program SHALL print one line to the error output
   with the number of commits and files kept out of the total, the files being those present after
   the last commit, for example
   `filter: 412 of 1530 commits, 96 of 640 files`. For the replay and `snapshot` it SHALL print
   the line only when the error output is a terminal, as the clone progress does; for `export` and
   `stats` it SHALL always print it.
6. WHEN no path of the history is selected, the program SHALL print one line that says no file
   matches and exit with status 1. Files that were deleted later count as selected, so a folder
   that no longer exists can be replayed. WHEN files are selected but no commit changes them, as
   with `--since`, the program SHALL print one line that says so and exit with status 1.
7. WITHOUT `--exclude` and `--only` the output SHALL be identical to today, byte for byte.
8. `--exclude` and `--only` SHALL be accepted by the replay, `--plain`, `snapshot`, `stats` and
   `export`, and SHALL work for a directory, a URL and a history file. WHEN the source is a history
   file, the patterns SHALL be matched against the paths stored in it, which are labels if the file
   was anonymized.
9. WHEN `export` is given a filter, the file SHALL hold only the selected paths and the commits
   that remain, and SHALL NOT record the patterns. `--max-commits` SHALL count the filtered
   commits. `--anonymize` SHALL be applied after the filters.
10. `snapshot --at` SHALL refer to the filtered commits.

## R3. Highlight an author

**User story:** as a user, I want to follow one person's work in the picture.

1. `--highlight NAME` SHALL draw every author named NAME in their usual colour and every other
   author in grey, in the skyline, the treemap and the petri map, and in the board, the ticker and
   the traffic.
2. The highlight SHALL NOT change which commits, files or changes are replayed, nor the colour
   the highlighted author would have without it, nor the counts. The output with `--plain` SHALL
   be unchanged.
3. NAME SHALL be compared with the author name as `history.Load` gives it (after `.mailmap`),
   ignoring case and surrounding spaces. It SHALL be a whole-name match, not a part of a name.
   Names that differ only by case are different authors to the history; WHEN NAME matches more
   than one of them, every one SHALL be highlighted, each in the colour it has without the option.
4. WHEN no author matches, the program SHALL exit with status 1 and a message that says so. It
   SHALL NOT list every author.
5. `--highlight` SHALL be accepted by the replay and by `snapshot`. The other authors' grey SHALL
   be readable against every scenery and every colour mode that has at least 256 colours: a name
   in grey drawn on the board or on the ticker row SHALL have a WCAG contrast of at least 4.5
   against its background, for every colour an author can have. WITH `--color none` the option
   SHALL have no visible effect, and the manual SHALL say so.
6. The highlight SHALL combine with the filters: the name is looked up in the filtered history.
7. WHILE a highlight is on, a tile of the treemap or the petri map, and a window of the skyline
   lit by a new file, of an author in grey SHALL flash only a little toward white when its file is
   added or changed, so that the authors who are not highlighted are never the brightest thing in
   the picture. The flash of a highlighted author, the red of a deleted file, and every picture
   WITHOUT a highlight SHALL be as they are without this rule.

## R4. Web link parameters

**User story:** as a user, I want to share a link that already shows the focus I chose.

1. The web player SHALL accept the link parameters `exclude`, `only` and `highlight`. `exclude` and
   `only` SHALL take a comma-separated list of patterns; because of that, a comma SHALL NOT be
   part of a pattern in a link.
2. The patterns SHALL be limited to 20, each to 100 characters, and the highlight name to 100
   characters. Over the limit the parameter SHALL be ignored and the player SHALL show a short
   message.
3. The filters SHALL be applied once, when the history is loaded, with the same Go code as the
   command line. The highlight SHALL be applied without reloading the history.
4. WHEN a filter selects no file, or the highlight name is unknown, the player SHALL show a short
   message and play the replay without the setting that failed. `exclude` and `only` count as
   one setting: WHEN either has a pattern that is refused, or together they select no file or no
   commit, both SHALL be left out. A list over a limit of R4.2 SHALL be left out alone.
5. The parameters SHALL be described in `docs/web-player.md`.
6. A parameter SHALL NOT be able to run script, load a file or change the page: patterns and names
   SHALL be treated as text and never put in a page as markup.

## R5. Quality

1. The matcher SHALL have table tests for every rule of R1, including `**`, escapes, a pattern
   that matches a directory, and the refused patterns, and a fuzz test: no input panics and a
   match never reads outside the path.
2. The filter SHALL be a pure function of the history and the patterns. Tests SHALL cover: `--only`
   with a folder, `--exclude` of a vendored folder, both together, a commit left empty, an empty
   commit that is dropped, no file selected, no commit left, `--since` with a filter, a history file with a filter,
   and the round trip: the `--plain` output of a filtered export equals the `--plain` output of
   the directory with the same filter.
3. Highlight tests SHALL cover the colour of the named author and of the others in each scene,
   two spellings of one name that differ by case, the contrast of the grey, the limited flash of
   an author in grey, and that the other output does not change.
4. WHEN the history is read from a Git repository, a filter SHALL NOT make a run on a large history
   slower than 5% of the time of loading it. A history file loads much faster, so the limit does not
   apply to it. In both cases a filter SHALL NOT keep a second copy of the history in memory after
   it returns.
5. README, `docs/web-player.md` and the help text SHALL describe the flags and the parameters.
