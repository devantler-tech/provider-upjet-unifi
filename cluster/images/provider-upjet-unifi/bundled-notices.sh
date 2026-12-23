#!/bin/sh
# Collect the license notices of every Go module inside the given programs.
# Each module version gets its own directory, because its notice can differ between versions.
# Fails when a module has no license, so an image never ships without its notices.
#
# Usage: bundled-notices.sh <output directory> <program>...
set -eu

out="$1"
shift
mkdir -p "$out"

modules="$(mktemp)"
for program in "$@"; do
	info="$(go version -m "$program")"
	found="$(printf '%s\n' "$info" | awk '$1 == "dep" || $1 == "=>" {print $2 "@" $3}')"
	if [ -z "$found" ]; then
		echo "cannot read the modules in $program" >&2
		exit 1
	fi
	printf '%s\n' "$found" >>"$modules"
done
sort -u -o "$modules" "$modules"

xargs go mod download <"$modules"

while IFS= read -r module; do
	dir="$(go list -m -f '{{.Dir}}' "$module")"
	target="$out/$module"
	mkdir -p "$target"
	(
		cd "$dir"
		find . -type f ! -name '*.go' ! -path '*/testdata/*' \
			\( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'NOTICE*' -o -iname 'COPYING*' -o -iname 'COPYRIGHT*' \) |
			while IFS= read -r file; do
				mkdir -p "$target/$(dirname "$file")"
				cp "$file" "$target/$file"
			done
		# Some modules state their license only in the README.
		if [ -z "$(find . -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' \))" ]; then
			grep -qiE '^#+ *(license|licence)' README.md 2>/dev/null || {
				echo "no license found for $module" >&2
				exit 1
			}
			cp README.md "$target/README.md"
		fi
	)
	echo "https://pkg.go.dev/$module" >>"$out/BUNDLED-SOURCES"
done <"$modules"

echo "collected notices for $(wc -l <"$modules") modules"
