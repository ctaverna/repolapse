# repolapse

Replay the history of any Git repository as a city skyline, in your terminal.

![Forty years of Go in eight seconds: the city grows from a single building site in 1972 to a skyline in 2012, while the camera pulls back](docs/go-1972-2012.gif)

Every directory is a building. As the commits play, buildings rise, windows light up in the
colour of whoever is working there, new districts go up under scaffolding, and the camera pulls
back as the city outgrows the screen. The sky follows the time of day of each commit. No browser,
no server: one Python file, reading `git log`.

*Above: the history of Go, from Brian Kernighan's "hello, world" (dated 1972) to Go 1.0 (March
2012), sped up eight times.*

## Try it

You need [uv](https://docs.astral.sh/uv/) and a terminal of at least 80×24 (120×40 looks best).

```bash
git clone https://github.com/ctaverna/repolapse.git
uv run repolapse/repolapse.py /path/to/any/repo
```

`uv` installs the only dependency, [rich](https://github.com/Textualize/rich), on the first run.
Ctrl+C exits.

| Option | Default | What it does |
|---|---|---|
| `--since`, `--until` | whole history | the window to replay, passed to `git log` |
| `--duration SECONDS` | 60 | length of the replay; the final city then stays on screen for three seconds with a summary |
| `--fps N` | 12 | frame rate |
| `--plain` | | print the frames as text instead of drawing them (also when the output is not a terminal) |

Some histories worth watching:

```bash
uv run repolapse.py go --until 2012-03-29T00:00:00          # Go, up to Go 1.0
uv run repolapse.py vim                                    # Bram Moolenaar, then the community
uv run repolapse.py cpython --until 2000-01-01T00:00:00    # Guido van Rossum in the 1990s
uv run repolapse.py sqlite --until 2010-01-01T00:00:00     # D. Richard Hipp's first decade
```

(Each name is a local clone of that project.)

A tip: give dates with a time, as above. `git log --until 2012-03-28` means "28 March at the
current time of day", so a date-only window can give a different number of commits depending on
when you run it.

## Where it comes from

repolapse started as a benchmark. I asked five open-weight models on Amazon Bedrock to write this
program from the same brief, with one round of code review, and wrote about it in [*"Five
open-weight models, one challenge: turn 40 years of Git history into a city. Watch what Amazon's
Ergo built"*](https://ctaverna.github.io/ergo-skyline/). The brief, the reviews, the harness and
every model's program are in
[repolapse-lab](https://github.com/ctaverna/repolapse-lab/tree/2026-12-ergo-open-weight/benchmarks/2026-12-ergo-open-weight).

**This first version is the program Amazon Ergo 1.0 wrote, after the review**, as it came out of
the test: the only changes are the file name and the program name in two error messages. It
passes every check of the benchmark on Go's history. From here on it is an ordinary open-source
project, and the code will change.

## How it works

- **The city plan is fixed.** The whole history is read first, and the final directory tree is cut
  into about 18 buildings (12 to 30 for unusual repositories): big directories are split into
  subdirectories, small top-level ones share a `suburbs` building, files at the root go into a
  `root` building. Buildings do not jump around as files come and go. A building's label is the
  deepest directory that currently holds all its files.
- **Floors are files.** The scale is files per floor, and it never goes down: when the tallest
  building reaches the top of the screen, the camera pulls back, by at most 25% per frame, and
  every building gets shorter.
- **Windows are commits.** A commit lights up a sparse sample of windows in its author's colour,
  which fade over about a second and a half. Added files flash as new construction, deleted ones
  flash before going dark.
- **The sky is the clock.** Each commit's local time of day sets the sky, smoothed so that
  commits hours apart do not make it flash between night and day.
- **The pace eases in.** The early, sparse years get more screen time than the busy later ones;
  every commit is applied exactly once, and the last one lands on the last frame.

## Good to know

- **Authors are counted as Git writes them**, like `git shortlog -sn`: someone who committed under
  two spellings appears twice, unless the repository has a `.mailmap`.
- **Histories with many merges are slow to load.** For every merge commit, this version runs a
  separate `git diff`, before the replay starts. A few hundred merges mean a wait of a minute
  (the first year of Git: 184 merges, about 70 seconds on a laptop); thousands of merges mean
  many minutes. Histories with few merges load in seconds. This is the first thing to fix.
- The program reads only `git log`, `git diff` and `git ls-tree`, never file contents, so a
  blobless clone (`git clone --filter=blob:none`) is enough, and much smaller.

## Plain mode

`--plain` prints every frame as text: the format the benchmark's checker reads, and handy for
tests.

```
FRAME <n> COMMIT <i>/<total> <YYYY-MM-DD> <short-hash>
SCALE <files-per-floor>
BUILDING <name>\t<files>\t<floors>
AUTHOR <name>\t<commits>
```

followed by `SUMMARY`, every author, and `TOTAL files=... commits=...`.

## License

[MIT](LICENSE).
