#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
# SPDX-License-Identifier: Apache-2.0
#
# Upload the archives to a draft, then publish it. A rerun resumes the draft.
# A published release is never changed.
set -euo pipefail

tag=${1:?usage: publish-release.sh <tag> <directory>}
dir=${2:?usage: publish-release.sh <tag> <directory>}

draft=$(gh release list --limit 100 --json tagName,isDraft \
  --jq ".[] | select(.tagName == \"$tag\") | .isDraft")
case $draft in
  false)
    echo "$tag is already published" >&2
    exit 1
    ;;
  true)
    gh release upload "$tag" "$dir"/* --clobber
    ;;
  '')
    prerelease=()
    if [[ $tag == *-* ]]; then prerelease=(--prerelease); fi
    gh release create "$tag" "$dir"/* --verify-tag --draft --generate-notes ${prerelease[@]+"${prerelease[@]}"}
    ;;
  *)
    echo "Several releases use $tag; delete the extra drafts" >&2
    exit 1
    ;;
esac
gh release edit "$tag" --draft=false
