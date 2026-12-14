#!/usr/bin/env bash
# Package the static binary from make release. Only tracked web assets belong in the archive.
set -euo pipefail
name=docsis-toolkit-${VERSION:?}-linux-${ARCH:?}
mkdir -p dist
files=(docsis-toolkit config.yaml.example web-config.example.yml README.md CHANGELOG.md LICENSE THIRD_PARTY_NOTICES.md)
git ls-files -z -- frontend ':!frontend/*.md' |
  tar -czf "dist/$name.tar.gz" --transform="s,^,$name/," "${files[@]}" --null -T -
