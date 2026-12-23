#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
# SPDX-License-Identifier: Apache-2.0
#
# Refuse to release unless the tag is a semantic version, is signed with a key
# GitHub can verify, and points to a commit on main.
set -euo pipefail

tag=${1:?usage: check-release-tag.sh <tag> <commit>}
commit=${2:?usage: check-release-tag.sh <tag> <commit>}

if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "$tag is not a semantic version tag" >&2
  exit 1
fi
git merge-base --is-ancestor "$commit" origin/main || {
  echo "$commit is not on main" >&2
  exit 1
}
read -r type object < <(gh api "repos/$GH_REPO/git/ref/tags/$tag" --jq '"\(.object.type) \(.object.sha)"')
if [[ $type != tag ]]; then
  echo "$tag is not an annotated tag" >&2
  exit 1
fi
read -r verified target < <(gh api "repos/$GH_REPO/git/tags/$object" --jq '"\(.verification.verified) \(.object.sha)"')
if [[ $verified != true || $target != "$commit" ]]; then
  echo "$tag has no verified signature for $commit" >&2
  exit 1
fi
