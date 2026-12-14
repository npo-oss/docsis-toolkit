# Installation

## Linux archives

Select the amd64 or arm64 archive and SHA256SUMS from the same [release](https://github.com/npo-oss/docsis-toolkit/releases). The [first run](../README.md#first-run) checks the selected archive and binds to loopback. A checksum detects damaged downloads. Obtain it through a trusted channel.

Run from a writable directory as an unprivileged user. The working directory holds `docsis-toolkit.db` and SQLite side files. Use `-f` for the matching frontend and `-c` for a private copy of [config.yaml.example](../config.yaml.example). Stop the service and back up the database, side files and configuration before upgrading. Keep example files separate from operator settings.

## Container

Use a numbered image once the corresponding release has been published. For a local checkout, build with `docker build -t toolkit:local .` and set `image=toolkit:local` instead.

```sh
image=ghcr.io/npo-oss/docsis-toolkit:1.0.0
cp -n config.yaml.example config.yaml
docker run --rm --name toolkit -p 127.0.0.1:8080:8080 \
  -v "$PWD/config.yaml:/opt/config.yaml:ro" \
  -v toolkit-data:/data "$image"
```

The distroless process runs as UID and GID 65532. Allow that identity to read the mounted configuration and write to the data volume. For bind mounts, grant access on the host without making credentials world-readable. Apply appropriate SELinux labels where required. The frontend is at `/opt/frontend`. To pass extra flags, retain the two default paths because Docker replaces CMD.

```sh
docker run --rm "$image" --version
docker run --rm "$image" --licenses
```

The example uses an external TFTP receiver. For `local`, mount its upload directory under `/data/pnm`. For `internal`, the process needs to bind UDP 69. In a dedicated Docker network namespace, `--cap-drop ALL --sysctl net.ipv4.ip_unprivileged_port_start=0` allows the non-root process to bind low ports. Limit access to the management network. Arrange routing for the initial request and the subsequent TFTP transfer ports. Verify an upload before using real captures. The configured IPv4 address must be reachable from the modems.

## Access and startup

The regular HTTP listener serves the UI, API and metrics. Protect all three with an authenticating reverse proxy or the exporter-toolkit `--web.config` option. Start from [web-config.example.yml](../web-config.example.yml) and configure the actual certificate, key and password hashes. With `--web.config-metrics-only`, the web settings and listen-address flag apply to metrics alone. The UI and API still bind on the configured HTTP port without authentication.

Keep SNMP secrets private. Restrict both incoming access and the destinations reachable by the server. An operator can select arbitrary addresses. Browser fetch metadata checks do not protect requests without that header. Pass the original request paths, methods, bodies and headers through a proxy. Allow time for synchronous captures.

Check `curl -fsS http://127.0.0.1:8080/api/v1/status` on a loopback installation. Read [configuration](configuration.md) before connecting devices and [operations](backend.md) for collection metrics.
