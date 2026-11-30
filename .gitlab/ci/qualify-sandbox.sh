#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

[[ "${CI_COMMIT_REF_PROTECTED:-}" == true ]]
[[ "${CI_ENVIRONMENT_NAME:-}" == onecloud-sandbox-qualification ]]
[[ "${CI_RUNNER_TAGS:-}" == *'"oneprovider-sandbox-qualification"'* ]]

# Fail closed if any scoped key is absent or is not the dummy value.
if [[ "${ONEPROVIDER_API_KEY:-}" != "oneprovider-qualification-only-api" ||
      "${ONEPROVIDER_CLIENT_KEY:-}" != "oneprovider-qualification-only-client" ]]; then
  echo "Qualification did not receive the expected dummy key pair." >&2
  exit 1
fi
unset ONEPROVIDER_API_KEY ONEPROVIDER_CLIENT_KEY
echo "Protected ref, dedicated runner tag, and dummy-only environment scope verified."
