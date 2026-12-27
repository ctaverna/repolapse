# Histories

What to replay: a repository on your disk, one on the web, or a file made from either; all of it, or some of its dates and
files. All of this works for every command.

## A repository, an address or a file

`REPO` is a local folder, the `https://` address of a public repository, or a history file made by
`repolapse export` (see below). Every command takes its options before, between or after `REPO`.

```bash
repolapse https://github.com/golang/go --until 2012-03-29T00:00:00
```

repolapse clones an address into a temporary folder, without file contents, and removes the folder when it
ends. Only `https://` addresses of public repositories are accepted. Nothing is ever asked for a
password, and an address with a user name or a token in it is refused. `--clone-timeout` is the longest time a clone may
take (two minutes if you do not say).

## Some of the dates

`--since DATE` and `--until DATE` are passed to `git log`. Give dates with a time: `git log --until 2012-03-28` means
"28 March at the current time of day", so a date-only window can give a different number of commits depending on when you
run it.

## Some of the files

`--exclude` leaves out files that say little, such as vendored or generated ones, and `--only`
replays a part of the repository. Both can be given more than once; `--exclude` wins over `--only`.

```bash
repolapse --exclude vendor --exclude '*.pb.go' my-repo
repolapse --only src/runtime --exclude testdata go
```

The picture is laid out on the files that are left, and the counts, the authors and their colours
follow them. A commit that changes none of them is not shown, and neither is a commit
with no changes at all, as most merges are.

A pattern looks like a line of `.gitignore`. Quote it, so that your shell does not expand it:

| Pattern | What it matches |
|---|---|
| `vendor`, `*.pb.go` | with no `/`: a file or a folder of that name, at any depth |
| `vendor/` | only a folder, at any depth |
| `src/gen`, `/vendor` | with a `/` before the end: from the root of the repository |
| `**/testdata`, `src/**/gen` | `**` is any number of folders, or none |
| `*`, `?`, `[a-z]`, `[!a-z]` | inside a name: any characters, one character, one of a set, one not in it |
| `\*` | the character after the backslash, as it is |

A folder that matches takes everything in it. Upper and lower case differ. The options work for
every command, and for a history file; in an anonymized one, the names to
match are the labels.

## Numbers only

`repolapse stats` prints the size of a history without drawing anything: commits, authors, files
and the first and last commit. It takes `--since`, `--until`, `--only` and `--exclude`. Use it
to choose a window, or to try a pattern, before a replay.

```bash
repolapse stats --since 2010-01-01T00:00:00 --until 2012-03-29T00:00:00 go
```

## Export a history

`repolapse export` writes a history as a JSON file, which every command above then accepts in place
of a repository. The file is small (Go, 69,000 commits, is 4.5 MB compressed) and holds no email
addresses, no full hashes and no local path.

```bash
repolapse export -o go.json.gz https://github.com/golang/go
repolapse go.json.gz                                   # replay it, no Git needed
repolapse export --anonymize -o shape.json.gz my-repo  # share the shape, not the names
```

A name ending in `.gz` is compressed. `--anonymize` replaces author names, directory and file names
and commit subjects by labels (`Author 1`, `dir-05`, `file-12`); the picture keeps its shape, but
its colours change, because they come from the names. Without it, names and paths are written as they
are. With `--only` or `--exclude` the file holds only the files and the commits that are left, and
does not say that something was left out. `--max-commits N` stops, instead of writing, a history with more commits. The format is
described in [`docs/history-format.md`](history-format.md).

## Play a history file in the browser

A history file plays in a web page too, with the same picture: the program is compiled to
WebAssembly and runs in your browser, so a file never leaves your machine unless you put it online.
The player is at <https://ctaverna.github.io/repolapse/play/>. Choose a file, or drop one on the
page, or give the address of one that is online:

```
https://ctaverna.github.io/repolapse/play/?src=https://example.org/go.json.gz
```

[`docs/web-player.md`](web-player.md) lists what the address can say (`duration`, `fps`, `t`,
`loop`, `embed`, and `exclude`, `only` and `highlight`, which are the flags of the same name), how to put a player in another page, and how to build it.
