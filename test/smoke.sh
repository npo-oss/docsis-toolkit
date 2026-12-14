#!/usr/bin/env bash
# Run from the repository root. Optional arguments prefix the binary for cross-architecture emulation.
set -euo pipefail
name=docsis-toolkit-${VERSION:?}-linux-${ARCH:?}
tmp=$(mktemp -d)
trap 'if [[ -n ${pid:-} ]]; then kill "$pid" 2>/dev/null || true; fi; rm -rf "$tmp"' EXIT
tar -xzf "dist/$name.tar.gz" -C "$tmp"
{
  git ls-files frontend ':!frontend/*.md'
  printf '%s\n' docsis-toolkit config.yaml.example web-config.example.yml README.md CHANGELOG.md LICENSE THIRD_PARTY_NOTICES.md
} | sort > "$tmp/files"
cd "$tmp/$name"
find . ! -type d -printf '%P\n' | sort | diff -u "$tmp/files" -
if readelf -l docsis-toolkit | grep INTERP; then echo 'Expected static executable'; exit 1; fi
"$@" ./docsis-toolkit --licenses > "$tmp/licenses"
grep -q 'github.com/mattn/go-sqlite3' "$tmp/licenses"
"$@" ./docsis-toolkit --version | grep -F "docsis-toolkit $VERSION ($COMMIT, linux/$ARCH, go"
"$@" ./docsis-toolkit -c config.yaml.example --web.listen-address=127.0.0.1:18080 &
pid=$!
export URL=http://127.0.0.1:18080
curl -fsS --retry 8 --retry-connrefused --retry-delay 1 "$URL/api/v1/status" -o /dev/null
kill -0 "$pid"
test -s docsis-toolkit.db
python3 - <<'PY'
import hashlib, json, os, re, urllib.request
from pathlib import Path
url = os.environ["URL"]
build = json.load(urllib.request.urlopen(url + "/api/v1/status"))["build"]
assert build["version"] == os.environ["VERSION"] and build["commit"] == os.environ["COMMIT"]
assert build["platform"] == "linux/" + os.environ["ARCH"] and build["go_version"].startswith("go")
html = urllib.request.urlopen(url).read().decode().replace(r"\/", "/")
assets = re.findall(r'/static/([a-f0-9]{12})(/[^"]+)', html)
assert assets and "{{" not in html and "ZgotmplZ" not in html
for digest, path in assets:
    data = urllib.request.urlopen(url + "/static/" + digest + path).read()
    assert data == Path("frontend" + path).read_bytes() and hashlib.sha256(data).hexdigest()[:12] == digest, path
for src in Path("frontend/js").glob("*.js"):
    if src.name.startswith(("modem", "cmts")):
        assert any(p == "/js/" + src.name for _, p in assets), src
print("Verified", len(assets), "hashed assets")
PY
