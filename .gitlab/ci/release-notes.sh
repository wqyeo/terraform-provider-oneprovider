#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

version=${1:?Specify the release version without v}
changelog=${2:-CHANGELOG.md}
if [[ ! "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "Expected a stable SemVer release version." >&2
  exit 1
fi

awk -v version="$version" '
  BEGIN { prefix = "## [" version "] - " }
  /^## / {
    active = 0
    if (index($0, prefix) == 1) {
      date = substr($0, length(prefix) + 1)
      if (date !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/) invalid = 1
      entries++
      active = 1
    }
    next
  }
  /^\[[^]]+\]: / { active = 0 }
  active && /^[[:space:]]*$/ {
    if (body != "") pending = pending "\n"
    next
  }
  active {
    if (body != "") body = body "\n" pending
    body = body $0
    pending = ""
  }
  END {
    if (invalid || entries != 1 || body == "") {
      print "Expected one nonempty, dated changelog section for " version "." > "/dev/stderr"
      exit 1
    }
    print body
  }
' "$changelog"
