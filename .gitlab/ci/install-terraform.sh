#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

version=${1:?Specify the Terraform version}
case "$version" in
  1.11.4) checksum=1ce994251c00281d6845f0f268637ba50c0005657eb3cf096b92f753b42ef4dc ;;
  1.17.2) checksum=e6f16b2f0b137ee5729caa8c4e79a3bae4ee261acd198a1fcfa8584a6296605b ;;
  *) echo "Terraform version has no pinned Linux amd64 checksum" >&2; exit 1 ;;
esac

if ! command -v unzip >/dev/null; then
  apt-get -qq update
  apt-get -qq install --no-install-recommends -y unzip
fi

archive="terraform_${version}_linux_amd64.zip"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
curl --fail --silent --show-error --output "$work/$archive" \
  "https://releases.hashicorp.com/terraform/${version}/${archive}"
printf '%s  %s\n' "$checksum" "$work/$archive" | sha256sum --check --strict
mkdir -p bin
unzip -oq "$work/$archive" terraform -d bin
