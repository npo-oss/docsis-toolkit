#!/usr/bin/env bash
# start the non-root runtime with an empty inventory and an internal TFTP listener
set -euo pipefail
image=${1:?}
test "$(docker image inspect -f '{{.Config.User}}' "$image")" = 65532:65532
docker run --rm --network none "$image" --version | grep -F "$VERSION ($COMMIT, linux/$ARCH,"
config=$(mktemp)
trap 'if [[ -n ${id:-} ]]; then docker logs "$id"; docker rm -f "$id"; fi; rm -f "$config"' EXIT
sed 's/tftp-method: "local"/tftp-method: "internal"/' config.yaml.example > "$config"
chmod 644 "$config"
id=$(docker run -d --cap-drop ALL --sysctl net.ipv4.ip_unprivileged_port_start=0 \
    -v "$config:/opt/config.yaml:ro,Z" -p 127.0.0.1::8080 "$image")
host=$(docker port "$id" 8080/tcp)
curl -fsS --retry 8 --retry-connrefused --retry-all-errors --retry-delay 1 "http://$host/api/v1/status" | grep -F "$COMMIT"
curl -fsS "http://$host/" | grep -F '/js/main.js'
