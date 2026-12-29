#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
# SPDX-License-Identifier: Apache-2.0
#
# Gather one verified archive per platform under release file names.
# Each input directory is a CI artifact named ranclean-<platform>-<attempt>.
set -euo pipefail

if [[ $# -ne 3 ]]; then
  echo 'usage: collect-release.sh <packages> <output> <tag>' >&2
  exit 2
fi
packages=$1 output=$2 tag=$3

mkdir -p "$output"
for platform in linux-amd64 linux-arm64 darwin-arm64; do
  # Rerunning a workflow keeps the artifacts of earlier attempts. Use the latest.
  latest=0
  for dir in "$packages/ranclean-$platform"-*/; do
    attempt=${dir%/}
    attempt=${attempt##*-}
    if [[ $attempt =~ ^[1-9][0-9]*$ ]] && ((attempt > latest)); then
      latest=$attempt
    fi
  done
  if ((latest == 0)); then
    echo "Expected a package for $platform" >&2
    exit 1
  fi
  dir=$packages/ranclean-$platform-$latest
  (cd "$dir" && shasum -a 256 -c SHA256SUMS)
  cp "$dir/ranclean.tar.gz" "$output/ranclean-$tag-$platform.tar.gz"
done
cd "$output"
shasum -a 256 ranclean-*.tar.gz > SHA256SUMS
