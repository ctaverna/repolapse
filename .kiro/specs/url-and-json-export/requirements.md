# Requirements: input from a URL and JSON export

Scope: two features that share one idea, a history that does not have to come from a local
directory. (1) `repolapse URL` clones a public repository into a temporary directory and replays
it. (2) `repolapse export` writes a history as a JSON file, and every command that takes a
repository also takes such a file. The file is what a web player and the
[gallery](https://ctaverna.github.io/projects/repolapse/gallery/) will read.

Out of scope: the web player, the gallery checks, GIF export. They consume the format defined here.

Glossary: *source* = a directory, a URL or a history file given as the argument. *History file* =
the JSON written by `export`. *Anonymize* = replace author names, paths and commit subjects by
neutral labels.

## R1. Input from a URL

**User story:** as a user, I want to run `repolapse https://github.com/owner/repo` without cloning
by hand.

1. WHEN the argument starts with `https://`, the program SHALL treat it as a URL. Any other
   argument SHALL be a local path, as today.
2. The program SHALL clone into a new temporary directory, with no checkout and no file contents
   (a bare, blobless clone), and SHALL delete the directory when it ends, also on error, on
   interrupt and on a closed pipe.
3. The program SHALL allow only the `https` transport for the clone and for anything the clone
   follows. `ssh`, `git`, `file`, `ext` and any other transport SHALL be refused, also when a URL
   redirects or a submodule or config would ask for them.
4. The program SHALL never ask for a password. WHEN the repository needs authentication, or does
   not exist, it SHALL print one line that says the repository is not public or not found, and
   exit with status 1.
5. The clone SHALL have a time limit (default 120 s, `--clone-timeout`). WHEN it is exceeded the
   program SHALL stop git and say so.
6. The program SHALL print progress to the error output only, and only when it is a terminal.
7. `--since` and `--until` SHALL work for URLs as they do for directories.
8. The replay of a URL SHALL be identical to the replay of a full clone of the same commit.

## R2. History file format

**User story:** as a maintainer, I want one small, documented file that holds everything the
player needs and nothing else.

1. The file SHALL be a JSON object with `format` equal to `"repolapse-history"` and an integer
   `version`, starting at 1. A reader SHALL refuse a higher major version with a clear message.
2. The file SHALL hold: `source` (an object with `url`, optional, and `name`), `anonymized`
   (boolean), `authors` (list of names), `paths` (list of distinct file paths), `initial` (indices
   into `paths`) and `commits`.
3. A commit SHALL hold: author index, author date `YYYY-MM-DD`, local hour, UTC offset, committer
   time in Unix seconds, short hash, subject, and its changes as one string of items, each a status letter followed by a path index (`"A0 M12"`).
   Statuses are the ones of `history.Change`.
4. The file SHALL NOT hold: email addresses, full hashes, the local path of the repository, or
   any other field not listed in item 2 and 3. WHEN a source has a `.mailmap`, names SHALL come
   out as `history.Load` gives them today.
5. Paths and authors SHALL be stored once and referred to by index, so the file stays small.
6. The output SHALL be the same bytes for the same history: fixed field order, no timestamps of
   the export, no map iteration order.
7. WHEN the output name ends in `.gz`, the file SHALL be gzip-compressed.
8. The format SHALL be described in `docs/history-format.md`, with a small example.

## R3. Export command

**User story:** as a user, I want `repolapse export SOURCE -o FILE`.

1. `repolapse export [options] SOURCE` SHALL write the history file to `-o FILE`, or to the
   standard output when `-o` is `-` or missing.
2. `--since`, `--until` and the URL rules of R1 SHALL apply.
3. The program SHALL print to the error output the number of commits, authors and files and the
   size of the file.
4. `--max-commits N` SHALL stop with an error that names the number, WHEN the history has more
   commits. It SHALL NOT drop commits silently.

## R4. Reading a history file

**User story:** as a user, I want to replay a file that someone shared.

1. Every command that takes a source (`repolapse`, `--plain`, `snapshot`, `stats`, `export`) SHALL
   accept a history file: a path that ends in `.json` or `.json.gz`, or whose first bytes are
   `{` or the gzip signature.
2. The replay of a history file SHALL give the same `--plain` output as the replay of the source
   it was made from (round trip), except for the repository name, which is `source.name`.
3. A malformed file, a path index out of range or an unknown status SHALL produce one clear
   message and exit status 1. It SHALL NOT panic, for any input.
5. WHEN `--since` or `--until` is given with a history file, the program SHALL refuse with a
   message, because the file already holds a fixed window.
6. A file SHALL be read with a size limit (default 64 MB after decompression), so a small
   compressed file cannot fill the memory.

## R5. Anonymize

**User story:** as a user, I want to share the shape of a private or personal history.

1. `--anonymize` SHALL replace each author by `Author N` (N from 1, by number of commits, ties by
   first appearance), each directory and file name by a stable label, and each commit subject by
   an empty string.
2. File extensions SHALL NOT be kept: the replay does not use them, and a name such as `.env`
   says too much. Directory depth SHALL be kept, and labels SHALL sort in the order of the names
   they replace, so that the replay decides in the same way.
3. The same input SHALL give the same labels on every run.
4. `source.url` SHALL be left out, `anonymized` SHALL be true, and the name of the repository
   SHALL be `anonymized`, unless `--name` gives another.
5. WITHOUT `--anonymize`, author names, paths and subjects SHALL be written as they are. The
   command SHALL print one line to the error output saying that names and paths are included.

## R6. Safety and robustness

1. A URL SHALL NOT be able to run a program, read a local file or write outside the temporary
   directory.
2. Tests SHALL cover: a local directory that looks like a URL, `file://`, `ssh://`,
   `git@host:path`, `ext::` and a URL with credentials. The last one SHALL be refused, so a token
   is never put in a command line that other users can see.
3. No new third-party dependency SHALL be added.

## R7. Quality

1. The JSON writer and reader SHALL stream: memory SHALL grow with the history, not with a copy
   of the history plus its text.
2. Tests SHALL include a round trip on a synthetic history and on the repository itself, a
   golden file for a small history, and a fuzz test of the reader.
3. WHEN git is not installed the message SHALL be the one `history` already gives.
