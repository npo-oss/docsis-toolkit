#!/usr/bin/env bash
# Package the static binary from make release. Only tracked web assets belong in the archive.
set -euo pipefail
name=docsis-toolkit-${VERSION:?}-linux-${ARCH:?}
mkdir -p dist
source_url="https://github.com/npo-oss/docsis-toolkit/blob/${COMMIT:?}"
sed -E "s@\((docs/[^)]+\.png)\)@($source_url/\1?raw=true)@g; s@\((docs/[^)]+\.md|CONTRIBUTING.md)\)@($source_url/\1)@g" README.md > dist/README.md
files=(docsis-toolkit config.yaml.example web-config.example.yml CHANGELOG.md LICENSE THIRD_PARTY_NOTICES.md)
git ls-files -z -- frontend ':!frontend/*.md' |
  tar -czf "dist/$name.tar.gz" --transform="s,^,$name/," "${files[@]}" --null -T - -C dist README.md
