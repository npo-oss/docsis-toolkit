#!/usr/bin/env bash
set -eu
tags() { python3 scripts/release-tags.py "$1" <<< $'v1.1.1\nv2.0.0\nv3.0.0-rc.1'; }
[[ $(tags abcd1234) == 'sha-abcd1234 main' ]]
[[ $(tags v1.2.0-rc.1) == '1.2.0-rc.1' ]]
[[ $(tags v1.1.0) == '1.1.0' ]]
[[ $(tags v1.0.9) == '1.0.9 1.0' ]]
[[ $(tags v1.10.0) == '1.10.0 1.10 1' ]]
[[ $(tags v2.0.1) == '2.0.1 2.0 2 latest' ]]
for bad in v1.1.1 v1.02.3 v1.2.3-beta v3.0.0-rc.1; do
  if tags "$bad" 2>/dev/null; then exit 1; fi
done
