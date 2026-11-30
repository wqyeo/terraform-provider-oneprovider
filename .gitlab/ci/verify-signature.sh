#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

sums=$(realpath "${1:?Specify the signed SHA256SUMS file}")
public_key=$(realpath "${2:?Specify the trusted public key file}")
fingerprint=${3:?Specify the independently verified primary key fingerprint}
fingerprint=${fingerprint^^}
if [[ ! "$fingerprint" =~ ^([[:xdigit:]]{40}|[[:xdigit:]]{64})$ ]]; then
  echo "Expected a full OpenPGP fingerprint." >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
gpg --homedir "$work" --batch --dearmor --output "$work/trusted.gpg" "$public_key"
gpgv --homedir "$work" --keyring "$work/trusted.gpg" --status-fd 1 "$sums.sig" "$sums" > "$work/status"
if ! awk -v expected="$fingerprint" '
  $1 == "[GNUPG:]" && $2 == "VALIDSIG" {
    signatures++
    if ((NF >= 12 ? $12 : $3) == expected) approved++
  }
  END {exit !(signatures == 1 && approved == 1)}
' "$work/status"; then
  echo "The checksum signature does not match the approved primary key." >&2
  exit 1
fi
(cd "$(dirname "$sums")"; sha256sum --check --strict "$(basename "$sums")")
