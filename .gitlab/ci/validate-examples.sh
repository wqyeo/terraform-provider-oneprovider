#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
version=0.1.0
os_arch="$(go env GOOS)_$(go env GOARCH)"
mirror="$work/mirror/registry.terraform.io/wqyeo/oneprovider/$version/$os_arch"
mkdir -p "$mirror"
go build -trimpath -o "$mirror/terraform-provider-oneprovider_v$version" .

export TF_CLI_CONFIG_FILE="$work/terraform.tfrc"
cat > "$TF_CLI_CONFIG_FILE" <<EOF
provider_installation {
  filesystem_mirror {
    path = "$work/mirror"
  }
}
EOF

shopt -s nullglob
for example in examples/*/; do
  # Registry documentation groups can contain snippets but no root module.
  terraform_files=("$example"*.tf)
  if ((${#terraform_files[@]} == 0)); then
    continue
  fi
  name=$(basename "$example")
  echo "Validating $name"
  mkdir "$work/$name"
  cp "${terraform_files[@]}" "$work/$name/"
  terraform -chdir="$work/$name" init -no-color -input=false
  terraform -chdir="$work/$name" validate -no-color
done
