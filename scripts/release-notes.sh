#!/bin/sh
# Prints the changelog's section of one version. Fails when there is none.
set -eu
awk -v v="$1" '/^## /{on=($2==v); next} on' "$(dirname "$0")/../CHANGELOG.md" | sed '/./,$!d' | grep . || {
    echo "CHANGELOG.md has no section for $1" >&2; exit 1; }
