#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-only
set -euo pipefail

mode=${1:?Expected draft or publish}
[[ "$mode" == draft || "$mode" == publish ]]
repo=${GITHUB_REPOSITORY:?Missing repository}
tag=${RELEASE_TAG:?Missing release tag}
sha=${SOURCE_COMMIT:?Missing source commit}
[[ "$sha" =~ ^[0-9a-f]{40}$ ]]
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]
git merge-base --is-ancestor "$sha" origin/main
python3 scripts/verify-release.py dist --publication
jq -e --arg tag "$tag" --arg sha "$sha" --arg repo "$repo" '
  .version == $tag and .tag == $tag and .source_commit == $sha and .repository == $repo
' dist/provenance.json >/dev/null

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
tag_object=$(gh api "repos/$repo/git/matching-refs/tags/$tag" |
  jq -c --arg ref "refs/tags/$tag" '[.[] | select(.ref == $ref) | .object] | first // empty')
if [[ -z "$tag_object" ]]; then
  [[ "$mode" == draft ]]
  gh api "repos/$repo/git/refs" -f ref="refs/tags/$tag" -f sha="$sha" >/dev/null
else
  kind=$(jq -er '.type' <<< "$tag_object")
  commit=$(jq -er '.sha' <<< "$tag_object")
  if [[ "$kind" == tag ]]; then
    annotation=$(gh api "repos/$repo/git/tags/$commit")
    jq -e --arg sha "$sha" '.object.type == "commit" and .object.sha == $sha' <<< "$annotation" >/dev/null
  elif [[ "$kind" != commit || "$commit" != "$sha" ]]; then
    echo "$tag points at a different object." >&2
    exit 1
  fi
fi

prerelease=false
if [[ "$tag" == *-* ]]; then prerelease=true; fi
release=$(gh api --paginate --slurp "repos/$repo/releases" |
  jq -c --arg tag "$tag" 'flatten | map(select(.tag_name == $tag)) | first // empty')
if [[ "$mode" == draft ]]; then
  if [[ -z "$release" ]]; then
    python3 scripts/release-notes.py --tag "$tag" --revision "$sha" --output "$work/notes.md"
    args=(--repo "$repo" --verify-tag --draft --title "$tag" --notes-file "$work/notes.md")
    if [[ "$prerelease" == true ]]; then args+=(--prerelease --latest=false); fi
    gh release create "$tag" "${args[@]}"
    release=$(jq -n --argjson pre "$prerelease" '{draft: true, prerelease: $pre, assets: []}')
  fi
  jq -e --argjson pre "$prerelease" '.draft and .prerelease == $pre' <<< "$release" >/dev/null
  for asset in dist/*; do
    name=${asset##*/}
    if jq -e --arg name "$name" '.assets | any(.name == $name)' <<< "$release" >/dev/null; then
      mkdir -p "$work/existing"
      gh release download "$tag" --repo "$repo" --pattern "$name" --dir "$work/existing"
      cmp "$asset" "$work/existing/$name"
    fi
  done
  for asset in dist/*; do
    name=${asset##*/}
    if ! jq -e --arg name "$name" '.assets | any(.name == $name)' <<< "$release" >/dev/null; then
      gh release upload "$tag" --repo "$repo" "$asset"
    fi
  done
else
  jq -e --argjson pre "$prerelease" '.prerelease == $pre' <<< "$release" >/dev/null
fi

mkdir "$work/download"
gh release download "$tag" --repo "$repo" --dir "$work/download"
python3 scripts/verify-release.py "$work/download" --publication
cmp dist/SHA256SUMS "$work/download/SHA256SUMS"

if [[ "$mode" == publish ]]; then
  if jq -e '.draft' <<< "$release" >/dev/null; then
    args=(--repo "$repo" --draft=false)
    if [[ "$prerelease" == true ]]; then args+=(--latest=false); fi
    gh release edit "$tag" "${args[@]}"
  fi
else
  pr=${RELEASE_PR:?Missing release PR number}
  [[ "$pr" =~ ^[0-9]+$ ]]
  gh label create 'autorelease: tagged' --repo "$repo" --force --color 0E8A16
  gh api "repos/$repo/issues/$pr/labels" -f 'labels[]=autorelease: tagged' >/dev/null
  labels=$(gh api "repos/$repo/issues/$pr/labels")
  if jq -e 'any(.name == "autorelease: pending")' <<< "$labels" >/dev/null; then
    gh api --method DELETE "repos/$repo/issues/$pr/labels/autorelease%3A%20pending"
  fi
fi
