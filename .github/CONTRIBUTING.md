# Contributing

Bug reports, ideas and pull requests are welcome. For a change that is more than a few lines,
please open an issue first, so we can agree on the idea before you spend time on it.

## Build and test

You need Go 1.24 or later and Git.

```bash
go build -o repolapse ./cmd/repolapse
go vet ./...
gofmt -l .                 # prints nothing when the code is formatted
golangci-lint run --config .github/golangci.yml ./...    # the CI uses v2.15.0
go test ./...
```

The CI runs the build, vet and tests on Linux, macOS and Windows, and the formatting and the lint
on Linux. A pull request needs all of them green.

Some tests are off until you give them something to read:

| Variable | What it enables |
|---|---|
| `REPOLAPSE_TEST_GO_REPO` | tests on the history of Go up to Go 1.0: a clone of [golang/go](https://github.com/golang/go) |
| `REPOLAPSE_CHECK_PLAIN` | the benchmark's checker, `check_plain.py` from [repolapse-lab](https://github.com/ctaverna/repolapse-lab) (needs the one above and `python3`) |
| `REPOLAPSE_PNG_DIR` | writes frames, a pull-back and the roofs as PNG files, to look at |

Golden files (frames and plain output of small repositories) are rewritten after a change you
meant to make with `go test ./internal/scene/skyline ./internal/plain -run Golden -update`. Look at
the difference before you commit it.

To see a change, `repolapse snapshot` draws one frame: `./repolapse snapshot --frame 300 REPO`.

## How the code is arranged

`docs/algorithms.md` explains it. In short: `history` reads Git, `plan` chooses the buildings,
`scene/skyline` is the city, `cell` and `out/term` turn it into text for a terminal, `out/player`
plays it, and `plain` prints it as text.

Rules that the tests rely on:

- **`Update` moves, `Render` reads.** All animation state changes in `City.Update`; `Render` and
  everything it calls only read. Drawing a frame, or not, must never change what comes later.
- **Nothing about the camera is written.** A pull-back is seen against the lines in the sky and
  the ruler, not read from a caption. A test fails if a frame contains words about it.
- **Text from the repository goes through `skyline.Clean`** before it is written to a terminal.
- **No new dependency** without an issue first. The binary is built with `CGO_ENABLED=0` and must
  run on macOS, Linux and Windows.
- **Tests must not need a file name with a control character on Windows**, where it is not allowed;
  see `cmd/repolapse/hostile_test.go`.

## Commits and pull requests

- One logical change in a commit. The first line says what changes, in the imperative ("Add",
  "Fix", "Keep"); the rest says why.
- Describe in the pull request what you tried and on what repository. A picture helps for a
  change in how the city looks.
- If behaviour changes, change `docs/algorithms.md` and the README in the same pull request.

Releases are made by the maintainer; see `docs/releasing.md`.

## License

By contributing you agree that your work is under the [MIT license](../LICENSE) of the project.
