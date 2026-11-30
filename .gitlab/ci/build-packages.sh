#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

if [[ -n "$(git status --porcelain --untracked-files=normal)" ]]; then
  echo "Package builds require a clean Git checkout." >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf -- "$work"; rm -f -- THIRD_PARTY_NOTICES' EXIT
version=2.20.3
archive=goreleaser_Linux_x86_64.tar.gz
curl --fail --silent --show-error --location --output "$work/$archive" \
  "https://github.com/goreleaser/goreleaser/releases/download/v$version/$archive"
printf '%s  %s\n' a36d5d7d07a5e538e052cef2a9f93f1cd4af493cf5a3712b9177c1ebe360f0e7 \
  "$work/$archive" | sha256sum --check --strict
tar -xzf "$work/$archive" -C "$work" goreleaser
"$work/goreleaser" check

CGO_ENABLED=0 go run github.com/google/go-licenses/v2@v2.0.1 check \
  --allowed_licenses Apache-2.0,BSD-2-Clause,BSD-3-Clause,ISC,MIT,MPL-2.0 .
CGO_ENABLED=0 go run github.com/google/go-licenses/v2@v2.0.1 save \
  --save_path "$work/licenses" .
{
  printf '%s\n\n' 'Third-party notices for terraform-provider-oneprovider' \
    'Obtain the corresponding dependency source with go mod download <module>@<version> or from the upstream module repository.'
  CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}' . |
    LC_ALL=C sort -u
  (
    cd "$work/licenses"
    LC_ALL=C find . -type f -print0 | LC_ALL=C sort -z |
      while IFS= read -r -d '' file; do
        printf '\n----- %s -----\n\n' "${file#./}"
        cat -- "$file"
        printf '\n'
      done
  )
} > THIRD_PARTY_NOTICES
test -s THIRD_PARTY_NOTICES

if [[ -n "${CI_COMMIT_TAG:-}" ]]; then
  [[ "${CI_COMMIT_REF_PROTECTED:-}" == true ]]
  git fetch --no-tags origin "$CI_DEFAULT_BRANCH"
  git merge-base --is-ancestor "$CI_COMMIT_SHA" FETCH_HEAD
  package_version=${CI_COMMIT_TAG#v}
  bash .gitlab/ci/release-notes.sh "$package_version" > "$work/release-notes.md"
  "$work/goreleaser" release --clean --skip=publish
else
  package_version=0.1.0-dev
  printf 'Development snapshot. See CHANGELOG.md for unreleased changes.\n' > "$work/release-notes.md"
  "$work/goreleaser" release --clean --skip=publish --snapshot
fi
cp terraform-registry-manifest.json "dist/terraform-provider-oneprovider_${package_version}_manifest.json"
cp "$work/release-notes.md" "dist/terraform-provider-oneprovider_${package_version}_release_notes.md"
