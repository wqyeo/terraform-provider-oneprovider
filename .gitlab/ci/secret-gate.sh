#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

verify_commit() {
  local sha=$1
  [[ "$sha" =~ ^[[:xdigit:]]{40}$ ]] || return 1
  if ! git cat-file -e "$sha^{commit}" 2>/dev/null; then
    git fetch --no-tags origin "$sha"
  fi
  git cat-file -e "$sha^{commit}"
}

if [[ "$(git rev-parse --is-shallow-repository)" != false ]]; then
  echo "Gitleaks requires a complete checkout." >&2
  exit 1
fi

head=${CI_MERGE_REQUEST_SOURCE_BRANCH_SHA:-${CI_COMMIT_SHA:?CI commit is required}}
verify_commit "$head"
range=$head
if [[ -n "${CI_COMMIT_BRANCH:-}" && "$CI_COMMIT_BRANCH" != "${CI_DEFAULT_BRANCH:?Default branch is required}" ]]; then
  git fetch --no-tags origin "refs/heads/$CI_DEFAULT_BRANCH"
  base=$(git merge-base FETCH_HEAD "$head")
  range="$base..$head"
elif [[ "${CI_PIPELINE_SOURCE:?CI pipeline source is required}" == push && -z "${CI_COMMIT_TAG:-}" ]]; then
  before=${CI_COMMIT_BEFORE_SHA:?Previous push SHA is required}
  if [[ "$before" != 0000000000000000000000000000000000000000 ]]; then
    verify_commit "$before"
    range="$before..$head"
  fi
fi

gitleaks git --redact=100 --no-banner --log-opts="$range" .
tree=$(mktemp -d)
trap 'rm -rf -- "$tree"' EXIT
git archive "$head" | tar -x -C "$tree"
gitleaks dir --redact=100 --no-banner "$tree"
