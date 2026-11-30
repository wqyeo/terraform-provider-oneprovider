#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

mode=${1:---check}
if [[ "$mode" != --check && "$mode" != --write ]]; then
  echo "Usage: $0 [--check|--write]" >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/bin" "$work/current"
binary=terraform-provider-oneprovider
if [[ "$(go env GOOS)" == windows ]]; then
  binary+=.exe
fi
go build -trimpath -o "$work/bin/$binary" .
cp -R examples "$work/"
if [[ -d templates ]]; then
  cp -R templates "$work/"
fi

cat > "$work/dev.tfrc" <<EOF
provider_installation {
  dev_overrides {
    "wqyeo/oneprovider" = "$work/bin"
  }
  direct {}
}
EOF
TF_CLI_CONFIG_FILE="$work/dev.tfrc" terraform -chdir="$work/examples/provider" \
  providers schema -json > "$work/full-schema.json"
# tfplugindocs expects the local provider name when reading a schema file.
jq -e '.provider_schemas["registry.terraform.io/wqyeo/oneprovider"] as $schema |
  select($schema != null) | .provider_schemas = {"oneprovider": $schema}' \
  "$work/full-schema.json" > "$work/schema.json"
go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.25.0 generate \
  --provider-dir "$work" --provider-name oneprovider --rendered-provider-name OneProvider \
  --providers-schema "$work/schema.json"

for entry in index.md data-sources resources; do
  if [[ -e "docs/$entry" ]]; then
    cp -R "docs/$entry" "$work/current/"
  fi
done
if [[ "$mode" == --check ]]; then
  diff -ru "$work/current" "$work/docs"
else
  for entry in index.md data-sources resources; do
    rm -rf -- "docs/$entry"
    if [[ -e "$work/docs/$entry" ]]; then
      cp -R "$work/docs/$entry" docs/
    fi
  done
fi
