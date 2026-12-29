#!/bin/sh
# Fails when dist/ lacks a file that the Terraform Registry needs.
set -eu
cd "$(dirname "$0")/../dist"
sums=$(ls terraform-provider-datadack_*_SHA256SUMS)
v=${sums#terraform-provider-datadack_}; v=${v%_SHA256SUMS}
grep -q "  terraform-provider-datadack_${v}_manifest.json\$" "$sums"
for p in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64 windows_arm64 freebsd_amd64 freebsd_arm64; do
    zip=terraform-provider-datadack_${v}_$p.zip
    grep -q "  $zip\$" "$sums"
    unzip -l "$zip" | grep -q "terraform-provider-datadack_v$v"
done
sha256sum --check --quiet --ignore-missing "$sums"
echo "all release files of $v are there"
