#!/bin/sh
# Puts the newest version of the changelog into the examples people copy: 1.2.3
# becomes "~> 1.2". `make docs` runs it, so a release cannot show an older one.
set -eu
cd "$(dirname "$0")/.."
version=$(awk '/^## [0-9]+\.[0-9]+\.[0-9]+/{split($2, v, "."); print v[1] "." v[2]; exit}' CHANGELOG.md)
[ -n "$version" ] || { echo "CHANGELOG.md has no version" >&2; exit 1; }
for file in README.md examples/provider/provider.tf templates/guides/getting-started.md.tmpl; do
    grep -q 'version = "~> [0-9.]*"' "$file" || { echo "$file has no version of the provider" >&2; exit 1; }
    sed "s/version = \"~> [0-9.]*\"/version = \"~> $version\"/" "$file" > "$file.new"
    cat "$file.new" > "$file" && rm "$file.new"
done
