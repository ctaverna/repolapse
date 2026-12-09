# Security

## Reporting a vulnerability

Please do not open a public issue for a security problem. Report it privately, with GitHub's
*Report a vulnerability* button on the [Security tab](https://github.com/ctaverna/repolapse/security)
of this repository.

Say what you ran, on what (a repository that triggers it is the best proof), and what happened. I
will answer as soon as I can, usually within a week, and tell you when it is fixed.

## Supported versions

The latest release. Fixes are made on `main` and released as a new version; older versions are not
patched.

## What counts

repolapse reads the history of a Git repository, and a repository is someone else's data. The
program is meant to be safe to run on a repository you do not trust. These are in scope:

- text from a repository (names of authors, files and directories, commit subjects) reaching the
  terminal in a way that sends it commands: escape sequences, or anything that changes what you
  see or what the terminal does;
- a repository, or a command-line argument, making the program run something it should not, or
  read or write a file it should not;
- a way to make the program use a lot of memory or time on a small input;
- the release process: a way to publish something under the name of this project.

Not in scope: the speed on very large histories (known: the history is read into memory; use
`--since` and `--until`), and the look of the picture.

## What the program does and does not do

- It runs `git` (`log`, `diff-tree`, `ls-tree`, `rev-parse`) and reads what it prints. It never
  reads the contents of files: on a clone made with `--filter=blob:none` it fetches nothing.
- It makes no network connection of its own. `git` may make one, if the repository is a partial
  clone that lacks something the commands ask for.
- Text from the repository goes through `skyline.Clean` before it is written to a terminal, in the
  picture and in `--plain` and `stats`. A test builds a repository with escape sequences in the
  author, the subject and the file names, and checks all three.
