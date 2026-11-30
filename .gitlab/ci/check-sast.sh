#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

report=${1:?Specify the GitLab SAST report path}
if ! jq -se '
  length == 1 and
  (.[0] |
    (.version | type == "string" and length > 0) and
    (.scan.type == "sast" and .scan.status == "success") and
    (.vulnerabilities | type == "array") and
    all(.vulnerabilities[];
      (.id | type == "string" and length > 0) and
      (.severity as $severity | ["Unknown", "Info", "Low", "Medium", "High", "Critical"] | index($severity) != null)
    )
  )
' "$report" >/dev/null; then
  echo "Required Go SAST report is missing, invalid, or reports a failed scan." >&2
  exit 1
fi

blocking=$(jq '[.vulnerabilities[] | select(.severity == "High" or .severity == "Critical")] | length' "$report")
if (( blocking > 0 )); then
  echo "Go SAST reported $blocking High or Critical findings." >&2
  exit 1
fi
