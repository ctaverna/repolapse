# Releasing

A release is made by pushing a tag. The workflow in `.github/workflows/release.yml` runs
[GoReleaser](https://goreleaser.com) with the configuration in `.github/goreleaser.yaml`, which:

1. runs `go vet` and `go test` again on the tagged commit;
2. builds a static binary (no cgo) for macOS, Linux and Windows, on `amd64` and `arm64`;
3. packs each as `repolapse_<version>_<os>_<arch>.tar.gz` (`.zip` on Windows), with `LICENSE`,
   `THIRD-PARTY-LICENSES.txt` and `README.md`, and writes `checksums.txt`;
4. creates the GitHub release, with notes made from the commits;
5. pushes a Homebrew cask to `ctaverna/homebrew-tap` and a Scoop manifest to
   `ctaverna/scoop-bucket`.

`repolapse --version` prints the version of the tag, without the `v`.

## Set up once

1. Create two public repositories, each with at least one commit (a README is enough):
   `ctaverna/homebrew-tap` and `ctaverna/scoop-bucket`.
2. Create a [fine-grained personal access token](https://github.com/settings/personal-access-tokens)
   whose resource owner is `ctaverna`, which can reach **only** those two repositories, with the
   permission *Contents: Read and write*. Give it the longest life you accept (at most a year) and
   note the date: **when it expires, releases stop at the last step.**
3. In this repository, add it as an Actions secret named `TAP_GITHUB_TOKEN`
   (*Settings → Secrets and variables → Actions*). The token that GitHub gives every workflow
   cannot write to other repositories, which is why this one is needed. Only the release job uses
   it; the checks that run on pull requests have no secrets.
4. Protect tags that start with `v` (*Settings → Rules → Rulesets*), so that only maintainers can
   create or delete them.

## Try it without publishing

- In *Actions → Release → Run workflow*, run it on a branch. It builds all six archives and keeps
  them for three days as the artifact `repolapse-snapshot`, to download and try on real Linux and
  Windows machines. Nothing is published.
- On your own machine: `goreleaser release --snapshot --clean --config .github/goreleaser.yaml`. The result is in `dist/`.
- Every pull request runs `goreleaser check`, so a broken configuration is found early.

## The web player

The web player (`web/`, built by `scripts/build-web.sh`) is published to GitHub Pages by
`.github/workflows/web.yml` when a version tag is pushed, at `/play/`, with a small home page at
the root. A pre-release tag (`v0.2.0-rc1`) builds and tests it but does not publish, so the page
of the last real release stays. Run by hand ("Run workflow"), it builds the site and keeps it for
three days as the artifact `web-player`.

Set up once: *Settings → Pages → Build and deployment → Source: GitHub Actions*. Nothing else is
needed: the workflow uses the token GitHub gives it. The site is the one at
`https://ctaverna.github.io/repolapse/`.

Before it publishes, the workflow runs the page in a real browser on the files that are about to
go out (`web/test/e2e.mjs`). Every pull request does the same in the `web` job of the CI.

## Rehearse with a pre-release

```bash
git tag -a v0.1.0-rc1 -m "repolapse 0.1.0-rc1"
git push origin v0.1.0-rc1
```

A tag with a suffix makes a GitHub *pre-release* with the archives, and leaves the tap and the
bucket alone. When done with it: `gh release delete v0.1.0-rc1 --cleanup-tag`.

## Release

From a green `main`:

```bash
git tag -a v0.1.0 -m "repolapse 0.1.0"
git push origin v0.1.0
```

When the workflow ends, check each way in:

```bash
brew install ctaverna/tap/repolapse && repolapse --version
scoop bucket add ctaverna https://github.com/ctaverna/scoop-bucket && scoop install repolapse
go install github.com/ctaverna/repolapse/cmd/repolapse@v0.1.0 && repolapse --version
shasum -a 256 -c checksums.txt --ignore-missing      # in the folder of a downloaded archive
```

Then edit the notes of the release if they need it: for the first one, the list of commits starts
at the beginning of the history.

## If it goes wrong

- **Before anything was published** (the tests or the build failed): fix it on `main`, delete the
  tag (`git push --delete origin v0.1.0; git tag -d v0.1.0`) and tag again.
- **After the release exists** (for example the token had expired and the tap was not updated):
  do not reuse the version. Go's module proxy remembers a version for good, so
  `go install ...@v0.1.0` would keep the first one. Fix the cause and release `v0.1.1`.
- **A tag that is not a version** (like `v0-python-ergo`, the tag of the original Python program)
  does not start the workflow, and GoReleaser ignores it (`git.ignore_tags`).

## About macOS

The binary is not signed with an Apple Developer ID and not notarized, so macOS refuses to run one
that was downloaded by hand:

- The Homebrew cask removes the quarantine mark from the binary after install
  (the `hooks` of `homebrew_casks` in `.github/goreleaser.yaml`).
- Whoever downloads an archive from the release page runs
  `xattr -d com.apple.quarantine repolapse` (it is in the notes of every release).

Signing and notarizing (the Apple Developer Program, and GoReleaser's `notarize`) would remove both
steps. Then delete the hook.

## Not done yet

Signed checksums or build attestations, a list of the software inside (SBOM), packages for winget,
`.deb` and `.rpm`, and a container image. None is needed to install the program.

## The licences of the libraries

`THIRD-PARTY-LICENSES.txt` holds the licences of the Go modules linked into the binary and of the Go
Mono font, copied from the module cache. When a dependency changes, run
`scripts/third-party-licenses.sh` and commit the result; a test fails while the file is out of date.
