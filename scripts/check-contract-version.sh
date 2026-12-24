#!/usr/bin/env bash
# scripts/check-contract-version.sh — the release's major.minor must be the
# pinned API contract's, and removing a public symbol needs a major bump.
#
# Usage: scripts/check-contract-version.sh [vX.Y.Z]   (or X.Y.Z, or a prerelease;
# without it, internal/version.Version)
#
# The public symbols of the last release, the highest stable tag of `origin`
# below this one, must all still exist (internal/apisymbols lists the missing
# ones), unless this release bumps the major, or before 1.0 the minor.
#
# The SDK shares its major.minor with the Poli Page API, so a release X.Y.z
# must pass the API contract X.Y. This reads the contract commit pinned in
# api-contract.pin (never its `vX.Y.Z` label), lists the
# contract repository's tags, and fails unless that commit carries a stable
# tag vX.Y.Z with the release's major.minor. Patch numbers are free.
#
# Run by scripts/release.sh and by the Release workflow. API_CONTRACT_REMOTE
# overrides the contract repository (to test against a local one).

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REMOTE="${API_CONTRACT_REMOTE:-https://github.com/poli-page/api-contract.git}"

fail() { echo "check-contract-version: $1" >&2; exit 1; }

[ "$#" -le 1 ] || fail "usage: $(basename "$0") [vX.Y.Z]"
[ "$#" -eq 1 ] || set -- "$(grep -oE '"[^"]*"' "$REPO_ROOT/internal/version/version.go" | tr -d '"')"
version="${1#v}"
if ! [[ "$version" =~ ^(([0-9]+)\.([0-9]+)\.[0-9]+)(-[0-9A-Za-z.-]+)?$ ]]; then
  fail "release version '$1' is not vX.Y.Z"
fi
core="v${BASH_REMATCH[1]}"
major="${BASH_REMATCH[2]}"
minor="${BASH_REMATCH[3]}"
release_minor="$major.$minor"

released="$(git -C "$REPO_ROOT" ls-remote --tags --refs origin)" || fail "cannot list the tags of origin"
previous="$(
  { awk '{ sub(/^refs\/tags\//, "", $2); print $2 }' <<<"$released" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' || true; echo "$core"; } \
    | sort -u -V | awk -v core="$core" '$0 == core { print previous; exit } { previous = $0 }'
)"
[ -n "$previous" ] || fail "origin has no release below v$version to compare the public symbols with"
# The Release workflow checks out the pushed tag alone.
git -C "$REPO_ROOT" rev-parse -q --verify "refs/tags/$previous" >/dev/null \
  || git -C "$REPO_ROOT" fetch --quiet origin "refs/tags/$previous:refs/tags/$previous" \
  || fail "cannot fetch the tag $previous from origin"

removed="$(cd "$REPO_ROOT" && go run ./internal/apisymbols "$previous")" \
  || fail "cannot compare the public symbols with those of $previous"
if [ -n "$removed" ]; then
  IFS=. read -r previous_major previous_minor _ <<<"${previous#v}"
  # Before 1.0 a breaking change bumps the minor (MIGRATION.md).
  if ! ((major > previous_major || (major == 0 && minor > previous_minor))); then
    fail "release v$version removes public symbols since $previous without a major bump (before 1.0, a minor one):"$'\n'"$removed"
  fi
  echo "public symbols removed since $previous, with a breaking version bump:"$'\n'"$removed"
fi

# The first line of api-contract.pin: "<40-hex commit> vX.Y.Z", read by every workflow that runs the contract.
contract_sha="$(sed -n '1s/^\([0-9a-f]\{40\}\) v[0-9][0-9A-Za-z.-]*$/\1/p' "$REPO_ROOT/api-contract.pin" 2>/dev/null || true)"
[ -n "$contract_sha" ] || fail "api-contract.pin: the first line must be '<40-hex commit> vX.Y.Z'"

tags="$(git ls-remote --tags "$REMOTE")" || fail "cannot list the tags of $REMOTE"

# An annotated tag is listed twice: its own object, then `^{}` with the commit
# it points at. A lightweight tag is listed once, with its commit.
stable_tags="$(
  awk -v sha="$contract_sha" '$1 == sha { ref = $2; sub(/^refs\/tags\//, "", ref); sub(/\^\{\}$/, "", ref); print ref }' <<<"$tags" \
    | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -u -V || true
)"
short_sha="${contract_sha:0:8}"
if [ -z "$stable_tags" ]; then
  fail "release v$version needs the API contract v$release_minor.x, but the pinned contract commit $short_sha has no stable vX.Y.Z tag: pin a released contract"
fi

while IFS= read -r tag; do
  if [[ "$tag" =~ ^v([0-9]+)\.([0-9]+)\. ]] && [ "${BASH_REMATCH[1]}.${BASH_REMATCH[2]}" = "$release_minor" ]; then
    echo "API contract $tag ($short_sha) matches release v$version"
    exit 0
  fi
done <<<"$stable_tags"

pinned="$(tr '\n' ' ' <<<"$stable_tags" | sed 's/ $//')"
# The newest of the commit's tags, which may carry two (an unchanged contract).
[[ "$(tail -n 1 <<<"$stable_tags")" =~ ^v([0-9]+)\.([0-9]+)\. ]]
fail "release v$version and the pinned API contract $pinned ($short_sha) differ in major.minor: pin the contract v$release_minor.x, or release v${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.x"
