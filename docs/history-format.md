# History file format

`repolapse export` writes a history as a JSON file, and every command that takes a repository also
takes such a file. This page describes version 1. The code is in `internal/histfile`.

A file ending in `.gz` is gzip-compressed. A reader also recognises gzip by its first bytes.

## Example

```json
{"format":"repolapse-history","version":1,"source":{"name":"demo","url":"https://github.com/o/demo"},"anonymized":false,
"authors":["Ada","Grace"],
"paths":["old/a.go","README.md","src/main.go"],
"initial":[0],
"commits":[{"a":0,"d":"2024-03-01","h":9.5,"z":"+01:00","t":1709283000,"s":"aaaaaaa","m":"first","c":"A1 A2"},
{"a":1,"d":"2024-03-02","h":23.25,"z":"Z","t":1709400000,"s":"bbbbbbb","m":"second","c":"M2 D0"}
]}
```

## Fields

| Field | Meaning |
|---|---|
| `format` | always `"repolapse-history"` |
| `version` | integer, `1`. A reader refuses any other value. |
| `source.name` | name of the repository, shown in the summary |
| `source.url` | address of the public repository, optional |
| `anonymized` | `true` when names, paths and subjects were replaced |
| `authors` | author names, each once |
| `paths` | file paths, each once |
| `initial` | indices into `paths`: files that exist before the first commit (a `--since` window) |
| `commits` | commits in replay order |

A commit:

| Key | Meaning |
|---|---|
| `a` | index into `authors` |
| `d` | author date, `YYYY-MM-DD`, in the author's own time zone |
| `h` | author's local time of day in hours, `0 <= h < 24` |
| `z` | UTC offset such as `+01:00`, or `Z` |
| `t` | committer time, Unix seconds |
| `s` | short hash |
| `m` | subject line |
| `c` | changes: items separated by a space, each a status letter and a path index, such as `"A1 M2 D0"` |

Status letters are the ones of `git diff-tree`: `A` added, `M` modified, `D` deleted, `T` type
changed. As in the replay itself, the changes of a commit are relative to the commit before it in
the file, not to its parent.

## Rules

- The fields `authors` and `paths` come before `initial` and `commits`. The writer always does so,
  and the reader needs it to read the file without keeping the text in memory.
- There is nothing else in a file: no email addresses, no full hashes, no local path. A reader
  refuses a field it does not know.
- The same history always gives the same bytes.
- Git paths are bytes, JSON text is Unicode: a path that is not valid UTF-8 is written with the
  replacement character.
- A reader stops at 64 MB after decompression, so a small compressed file cannot fill the memory.
