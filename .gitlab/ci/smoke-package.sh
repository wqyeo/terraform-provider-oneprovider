#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

version=${1:?Specify the package version}
revision=${2:?Specify the expected source revision}
prefix="terraform-provider-oneprovider_$version"
archive="${prefix}_linux_amd64.zip"
binary="terraform-provider-oneprovider_v$version"
sums="${prefix}_SHA256SUMS"
manifest="${prefix}_manifest.json"

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mirror="$work/mirror/registry.terraform.io/wqyeo/oneprovider"
mkdir -p "$mirror" "$work/example"

(
  cd dist
  sha256sum --check --strict "$sums"
  diff -u <(printf '%s\n' "$archive" "$manifest" | sort) \
    <(awk '{print $2}' "$sums" | sort)
  cmp "$manifest" ../terraform-registry-manifest.json
  diff -u <(printf '%s\n' LICENSE THIRD_PARTY_NOTICES "$binary" | sort) \
    <(unzip -Z1 "$archive" | sort)
  unzip -p "$archive" LICENSE | cmp - ../LICENSE
  unzip -p "$archive" THIRD_PARTY_NOTICES > "$work/third-party"
  test -s "$work/third-party"
  unzip -p "$archive" "$binary" > "$work/$binary"
  cp "$archive" "$mirror/"
)
go version -m "$work/$binary" | grep -F "vcs.revision=$revision"
go version -m "$work/$binary" | grep -F 'vcs.modified=false'
chmod +x "$work/$binary"
test "$("$work/$binary" -version)" = "$version"
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -mode=binary "$work/$binary"

export TF_CLI_CONFIG_FILE="$work/terraform.tfrc"
cat > "$TF_CLI_CONFIG_FILE" <<EOF
provider_installation {
  filesystem_mirror {
    path = "$work/mirror"
  }
}
EOF
cat > "$work/example/main.tf" <<EOF
terraform {
  required_providers {
    oneprovider = {
      source  = "wqyeo/oneprovider"
      version = "= $version"
    }
  }
}
EOF
terraform -chdir="$work/example" init -no-color -input=false
terraform -chdir="$work/example" providers schema -json > "$work/schema.json"
grep -o -m1 '"registry.terraform.io/wqyeo/oneprovider"' "$work/schema.json"
