#!/bin/sh
# Writes the licences of what is linked into the repolapse binary: the Go modules
# it is built with, the Go Mono font it holds, and the Jersey 15 font of the arcade page. The texts are taken from the
# module cache, as they are, not written here.
#
#   scripts/third-party-licenses.sh [FILE]
#
# FILE defaults to THIRD-PARTY-LICENSES.txt at the root of the repository. Run it
# again when a dependency changes; a test fails when the list is out of date.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
out=${1:-$root/THIRD-PARTY-LICENSES.txt}
tab=$(printf '\t')
rule='================================================================================'

cd "$root"
modules=$(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}	{{.Version}}	{{.Dir}}{{end}}{{end}}' ./cmd/repolapse | sort -u)

{
	printf 'Third-party licences\n\n'
	printf 'repolapse is linked with the Go modules below, and holds the Go Mono and Jersey 15 fonts. Their\n'
	printf 'licences follow, as their authors wrote them. repolapse itself is under the licence in\n'
	printf 'the file LICENSE.\n\n'
	printf 'Modules:\n'
	printf '%s\n' "$modules" | while IFS=$tab read -r path version dir; do
		printf '  %s %s\n' "$path" "$version"
	done
	printf '  Go Mono (font), from golang.org/x/image\n'
	printf '  Jersey 15 (font), in the pages of the arcade command\n'

	printf '%s\n' "$modules" | while IFS=$tab read -r path version dir; do
		printf '\n%s\n%s %s\n%s\n\n' "$rule" "$path" "$version" "$rule"
		found=0
		for name in LICENSE LICENSE.txt LICENSE.md COPYING PATENTS; do
			if [ -f "$dir/$name" ]; then
				if [ "$found" = 1 ]; then printf '\n--- %s ---\n\n' "$name"; fi
				cat "$dir/$name"
				found=1
			fi
		done
		if [ "$found" = 0 ]; then
			echo "no licence file in $path $version" >&2
			exit 1
		fi
	done

	imagedir=$(printf '%s\n' "$modules" | while IFS=$tab read -r path version dir; do
		if [ "$path" = golang.org/x/image ]; then printf '%s' "$dir"; fi
	done)
	printf '\n%s\nGo Mono font (golang.org/x/image/font/gofont)\n%s\n\n' "$rule" "$rule"
	cat "$imagedir/font/gofont/ttfs/README"

	printf '\n%s\nJersey 15 font (internal/arcade/page/OFL.txt)\n%s\n\n' "$rule" "$rule"
	cat internal/arcade/page/OFL.txt
} >"$out"
echo "wrote $out"
