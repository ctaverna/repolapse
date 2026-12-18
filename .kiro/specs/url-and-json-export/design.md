# Design: input from a URL and JSON export

## Data flow

```
 directory ──────────────┐
 https URL ─► clone ─────┤                       ┌──► plan.Build ─► skyline ─► player / plain / snapshot
 history file ─► decode ─┴─► history.History ────┤
                                                 └──► encode ─► history file   (repolapse export)
```

`history.History` stays the one model. The three sources all end in it, so the city code does not
change.

## Packages

- `internal/source`: `Open(ctx, arg, Options) (*history.History, io.Closer, error)`. It decides
  between directory, URL and file, and returns a closer that removes the temporary clone.
  `cmd/repolapse` calls it instead of `history.Load`.
- `internal/history/clone.go`: `Clone(ctx, url, dir, timeout)`. It uses the same `runGit` helpers.
- `internal/histfile`: `Encode(w, *History, EncodeOptions)` and `Decode(r, DecodeOptions)`.
  It imports `history`, never the other way round.
- `internal/histfile/anon.go`: the anonymizer, a pure function from `*History` to `*History`.

## URL and clone

Command:

```
git -c protocol.allow=never -c protocol.https.allow=always \
    -c core.hooksPath=/dev/null -c credential.helper= \
    clone --bare --filter=blob:none --no-tags --single-branch URL DIR
```

- `--filter=blob:none` keeps commits and trees, which is all `diff-tree --no-renames` needs. The
  only blob read is a `.mailmap`, fetched on demand. To be checked on a large repository in task 1.
- `GIT_TERMINAL_PROMPT=0` is already in `gitEnv`. Add `GIT_ASKPASS=true` and
  `GIT_CONFIG_NOSYSTEM=1` for the clone.
- A URL with a user or password (`https://user:pw@host/...`) is refused before git runs.
- The temporary directory comes from `os.MkdirTemp`, mode 0700. A deferred `RemoveAll`, plus the
  signal handling the player already has, removes it.
- Errors: git's "Authentication failed", "could not read Username" and "Repository not found" all
  map to one message. Other failures show the last line of git's error output.
- Timeout: `context.WithTimeout`; `runGit` already kills the process on cancel.

## File format (version 1)

```json
{
  "format": "repolapse-history",
  "version": 1,
  "source": {"name": "repo", "url": "https://github.com/owner/repo"},
  "anonymized": false,
  "authors": ["Ada", "Grace"],
  "paths": ["README.md", "src/main.go"],
  "initial": [],
  "commits": [
    {"a": 0, "d": "2024-03-01", "h": 9.5, "z": "+01:00", "t": 1709283000,
     "s": "abc1234", "m": "First commit", "c": "A0 A1"}
  ]
}
```

- Short keys on commits, because there can be tens of thousands of them. `docs/history-format.md`
  names each one.
- `c` is one string: the changes separated by spaces, each a status letter followed by the path
  index (`"A0 M12 D7"`). It is much smaller than a list of pairs (task 1: 4.5 MB against 5.1 MB
  gzipped for the Go history).
- Fixed field order comes from encoding with a struct, not a map.
- Encode writes with `bufio` and `encoding/json` on small structs, one commit at a time. Decode
  uses `json.Decoder` with `Token` to walk the top-level arrays, so the whole text is never in
  memory.
- Version: `version` is an integer. A reader accepts 1 and refuses anything else, naming both.

## Size

Measured on the Go repository (69 610 commits, 3 019 authors, 34 227 paths), blobless bare clone:
loading takes 4.4 s; the file is 23 MB as text and 4.5 MB gzipped. Without commit subjects it is
2.7 MB gzipped, so subjects are about 40% of it. A small repository is a few tens of kilobytes. The
gallery limit therefore has to be about 5 MB gzipped, not 2 MB. `--max-commits` stays as a guard
(R3.4); no lossy thinning is added.

## Anonymize

- Authors: sort by commit count descending, ties by first appearance, label `Author 1…`.
- Paths: each distinct directory name and each distinct file name gets a label (`dir-012`,
  `file-0480`), in the sorted order of the names it replaces, zero-padded, so labels sort like the
  names did. The extension goes too. The mapping is built once, so the same name gets the same
  label everywhere.
- Subjects are emptied. `source.url` is dropped. Short hashes become their position (`#1234`).
- Checked in task 4: the drawing uses names only for grouping by directory, for sorting and, through
  a checksum, for colours and window positions. It never reads an extension. Colours therefore
  change in an anonymized city; the buildings, floors and counts do not (tested).

## Reading by extension or by content

`source.Open`:

1. `https://` prefix: URL.
2. Else, if it is a file (not a directory): read the first bytes; `{` is JSON, `1f 8b` is gzip.
3. Else: directory, as today.

The extension is not trusted alone.

## Errors and exit codes

Same as today: 1 for failures, 2 for usage, 127 for missing git. A history file does not need git,
so a missing git is only an error for directories and URLs.

## Testing

- Unit: URL checks (a table of accepted and refused strings), anonymizer, encoder golden file.
- Round trip: `Load` → `Encode` → `Decode` gives an equal `History` (field by field), and the
  `--plain` output is identical, on a synthetic repository from `internal/testrepo` and on this
  repository.
- Clone: a test serves a bare repository over `file://`, which the clone refuses (R1.3), so the
  positive test uses a local `httptest` server with git's smart HTTP backend if `git http-backend`
  exists, and is skipped otherwise. The Go history test stays behind its gate.
- Fuzz: `FuzzDecode`, seeded with valid files and broken variants.
- Cleanup: a test checks that the temporary directory is gone after success, error, cancel.
