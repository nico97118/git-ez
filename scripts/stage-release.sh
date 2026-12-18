#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-only
set -euo pipefail

mode=${1:?Expected draft or automatic}
[[ "$mode" == draft || "$mode" == automatic ]]
export GH_REPO=${GITHUB_REPOSITORY:?Missing repository}
tag=${RELEASE_TAG:?Missing release tag}
sha=${SOURCE_COMMIT:?Missing source commit}
id=${RELEASE_ID:?Missing release ID}
[[ "$id" =~ ^[0-9]+$ ]]
endpoint="repos/$GH_REPO/releases/$id"
[[ "$sha" =~ ^[0-9a-f]{40}$ ]]
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]
git merge-base --is-ancestor "$sha" origin/main
python3 scripts/verify-release.py dist --publication
jq -e --arg tag "$tag" --arg sha "$sha" --arg repo "$GH_REPO" '
  .version == $tag and .tag == $tag and .source_commit == $sha and .repository == $repo
' dist/provenance.json >/dev/null

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ref="refs/tags/$tag"
# For annotated tags Git lists the peeled commit (ref^{}) after the tag object.
tag_target() {
  git -c 'credential.helper=!gh auth git-credential' ls-remote --sort=refname --tags origin "$ref" "$ref^{}" |
    awk -v ref="$ref" '$2 == ref || $2 == ref "^{}" {sha=$1} END {print sha}'
}
target=$(tag_target)
[[ -z "$target" || "$target" == "$sha" ]]

prerelease=false
if [[ "$tag" == *-* ]]; then prerelease=true; fi

# verify-release already checked every local file against this inventory.
export LC_ALL=C
(cd dist && cat SHA256SUMS && sha256sum SHA256SUMS) | sort > "$work/expected"
inventory() {
  release=$(gh api "$endpoint")
  jq -e --argjson pre "$prerelease" --argjson id "$id" --arg tag "$tag" --arg sha "$sha" '
    .id == $id and .tag_name == $tag and .target_commitish == $sha and .author.login == "github-actions[bot]" and
    (.draft | type == "boolean") and (.assets | type == "array") and
    (.prerelease == $pre or (.draft and .prerelease == true and ($tag | startswith("v0."))))
  ' <<< "$release" >/dev/null
  jq -ej '.body' <<< "$release" > "$work/body"
  git show "$sha:CHANGELOG.md" | python3 scripts/release_notes.py "$tag" "$work/body" > "$work/notes"
  jq -r '.assets[] |
    if .state == "uploaded" and (.digest | test("^sha256:[0-9a-f]{64}$"))
    then (.digest | ltrimstr("sha256:")) + "  " + .name
    else error("Incomplete release asset: " + .name) end' <<< "$release" | sort > "$work/remote"
}

inventory
if jq -e '.draft' <<< "$release" >/dev/null; then
  # Reject extra or changed files before uploading anything on a retry.
  if [[ -n "$(comm -13 "$work/expected" "$work/remote")" ]]; then
    echo "Draft assets differ from the qualified build." >&2
    exit 1
  fi
  comm -23 "$work/expected" "$work/remote" > "$work/missing"
  if [[ -s "$work/missing" ]]; then
    # gh release upload selects by tag. Bind every write to the original draft ID.
    while read -r _ name; do
      curl --fail-with-body --silent --show-error -o /dev/null \
        -H "Authorization: Bearer $GH_TOKEN" -H "Content-Type: application/octet-stream" \
        --data-binary "@dist/$name" "https://uploads.github.com/$endpoint/assets?name=$(jq -rn --arg n "$name" '$n|@uri')"
    done < "$work/missing"
    inventory
  fi
fi
diff -u "$work/expected" "$work/remote"
if ! jq -e '.draft' <<< "$release" >/dev/null; then
  cmp "$work/body" "$work/notes"
else
  # Release Please marks even unsuffixed 0.x drafts as prereleases.
  args=()
  if [[ "$prerelease" == false ]] && jq -e '.prerelease' <<< "$release" >/dev/null; then
    args+=(-F prerelease=false)
  fi
  if [[ "$mode" == automatic ]]; then
    args+=(-F draft=false)
    if [[ "$prerelease" == true ]]; then
      args+=(-f make_latest=false)
    else
      args+=(-f make_latest=true)
    fi
  fi
  if (( ${#args[@]} )) || ! cmp -s "$work/body" "$work/notes"; then
    gh api -X PATCH "$endpoint" -F "body=@$work/notes" "${args[@]}" |
      jq -e --argjson id "$id" --arg mode "$mode" --argjson pre "$prerelease" '
        .id == $id and .draft == ($mode == "draft") and .prerelease == $pre' >/dev/null
  fi
  if [[ "$mode" == draft ]]; then exit 0; fi
fi
# GitHub creates the remote tag on publication.
[[ "$(tag_target)" == "$sha" ]]
