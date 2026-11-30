#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

version=v0.11.0
archive="shellcheck-${version}.linux.x86_64.tar.xz"
if ! command -v xz >/dev/null; then
  apt-get -qq update
  apt-get -qq install --no-install-recommends -y xz-utils
fi
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
curl --fail --silent --show-error --location --output "$work/$archive" \
  "https://github.com/koalaman/shellcheck/releases/download/$version/$archive"
printf '%s  %s\n' 8c3be12b05d5c177a04c29e3c78ce89ac86f1595681cab149b65b97c4e227198 \
  "$work/$archive" | sha256sum --check --strict
tar -xJf "$work/$archive" -C "$work" "shellcheck-$version/shellcheck"
"$work/shellcheck-$version/shellcheck" .gitlab/ci/*.sh
