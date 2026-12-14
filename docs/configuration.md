# Configuration

## Connecting your network

Copy [config.yaml.example](../config.yaml.example) to a private file. Replace the illustrative addresses and credentials below. Check access from the service host. Use a reachable IPv4 address for PNM uploads.

```yaml
docsis-toolkit:
  http-port: 8080
  serve-frontend: true
  tftp-server: 192.0.2.10          # address the modems upload PNM files to
  tftp-method: "internal"          # internal | local | http, see below
  cmts-discovery-interval: 60      # seconds between CMTS polls
  cmts-discovery-cleanup-hours: 10 # forget modems not seen for this long
  cm-mac-discovery-method: "db"    # how a MAC address is resolved to a modem IP: db | dns
  nameservers: []

default:                           # SNMP profile used for cable modems
  snmp_version: "2c"
  read_community: "modem-read"
  write_community: "modem-write"

cmts:                              # one entry per CMTS, keyed by lowercase hostname
  cmts1.example.com:
    snmp_version: "3"
    security_level: "authPriv"
    username: "snmp_user"
    auth_protocol: "SHA"
    auth_password: "change-me"
    priv_protocol: "AES"
    priv_password: "change-me"
```

SNMPv3 support has not been validated on the maintainer’s hardware. Check security level, authentication and privacy settings before deployment.

Restart the toolkit. The UI is available immediately while the collector polls each CMTS in the background. A banner shows until the first pass finishes, and `GET /api/v1/status` reports `starting` until then and `ready` afterwards. Inventory from earlier runs stays available in the meantime.

### Looking up modems

Every modem page accepts an IP address, hostname or MAC address.

- `cm-mac-discovery-method: db` resolves MACs from the inventory the CMTS collector builds. This is the recommended mode.
- `cm-mac-discovery-method: dns` turns a MAC into a hostname using `cm-mac-discovery-dns` (`dns-prefix`, `dns-suffix`, `dns-mac-format`) and resolves it through `nameservers`.

### Receiving PNM files

Captures make the modem upload a file to `tftp-server`. Choose how the toolkit gets that file:

| `tftp-method` | Use when | Behaviour |
| --- | --- | --- |
| `internal` | The toolkit should receive uploads itself | Runs a TFTP server on UDP port 69. It accepts only the filenames of pending captures (32 MiB limit). |
| `local` | Another TFTP server writes into a directory the toolkit can read | Reads the file from `./pnm/` in the working directory (`/data/pnm` in Docker). |
| `http` | Your TFTP server also serves its files over HTTP | Downloads the file from `http://<tftp-server>/<filename>`. |

Spectrum captures over SNMP do not need TFTP. Send `{"force_tftp":true}` in the JSON body to request a file-based capture instead.

### Firmware catalogue (optional)

```yaml
modem-firmware:
  - model: "EXAMPLE-CM1"
    current: "1.2.3"
    firmwares:
      - version: "1.2.3"
        filename: "example-cm1-1.2.3.bin"
        upgrade-path: "current"   # "current" or the exact version a modem must be running
        avaliable: true           # key spelling is intentional for config compatibility
        comment: "Recommended"
```

The model and current version are parsed from the modem's `sysDescr` (`<<MODEL: …; SW_REV: …>>`).

## Command-line flags

| Flag | Default | Description |
| --- | --- | --- |
| `-c` | `config.yaml` | Configuration file. |
| `-f` | `./frontend` | Frontend directory. Set `serve-frontend: false` to run API-only. |
| `--web.listen-address` | | Listen address, for example `127.0.0.1:8080`. Overrides `http-port`. |
| `--web.config` | | [exporter-toolkit web config](https://github.com/prometheus/exporter-toolkit/blob/master/docs/web-configuration.md) for TLS and basic auth. See `web-config.example.yml`. |
| `--web.config-metrics-only` | `false` | Apply `--web.config` to `/metrics` only, on a separate listener (default port 9090). The UI and API stay on plain HTTP. |
| `--web.read-timeout` | `30s` | HTTP server read timeout. |
| `--web.write-timeout` | `5m` | HTTP server write timeout. Keep it longer than your slowest PNM capture. |
| `--version` | | Print application version, commit, OS/CPU and Go version. |
| `--licenses` | | Print the licenses of docsis-toolkit, the Go standard library and every compiled-in module, then exit. |

Set `debug: true` in the config or `DEBUG=true` in the environment for verbose logging.

## Configuration reference

`config/config.go` loads `config.yaml` into the following structures:

### `docsis-toolkit`

- `nameservers` – DNS servers used for modem lookups, tried in turn (IPv4 or IPv6).
- `tftp-server` – the address modems upload PNM files to, for every `tftp-method`. Use an address the modems can reach.
- `tftp-method` – one of `internal`, `local`, or `http`. Prefer `internal` for end-to-end control; fall back when policy forbids inbound TFTP.
- `modem-fw-tftp-server` – reserved for firmware downloads. The current API only lists firmware recommendations.
- `http-port` – HTTP listen port; 80 when unset or 0. `--web.listen-address` overrides it.
- `serve-frontend` – when true, static assets are served from the frontend directory. Disable when another service is handling UI duties.
- `bulk-spectrum-concurrency` – default `0` (unlimited). Server-wide cap on concurrent captures from `POST /api/v1/modems/bulk/captures/spectrum`.
- `cmts-discovery-interval` – positive polling interval in seconds, default 60.
- `cmts-discovery-cleanup-hours` – positive retention period for stale database entries in hours, default 10.
- `cm-mac-discovery-method` – `db` resolves MACs from the locally collected modem table, `dns` resolves them using configured DNS names. Direct IP and hostname lookups remain available. A third value, `snmp`, only affects the location endpoint (it reads the MAC from the modem); everywhere else it behaves like `dns`.
- `cm-mac-discovery-dns` – prefixes, suffixes, and MAC formatting when the DNS discovery method is selected. Lets you match vendor-specific FQDN schemes.

### `default`

SNMP settings used for direct modem queries:

- `snmp_version` – `2c` or `3`.
- `read_community`, `write_community` – SNMPv2c credentials.
- `security_level`, `username`, `auth_protocol`, `auth_password`, `priv_protocol`, `priv_password` – SNMPv3 parameters. `security_level` is `authPriv` (default), `authNoPriv` or `noAuthNoPriv`; protocols default to SHA and AES. The collector, API and modem locator all read them the same way.

### `cmts`

Map of lowercase CMTS hostnames to complete per-device SNMP settings.

### `modem-firmware`

Optional firmware catalogue: model identifiers, preferred `current` version, and upgrade paths, used by `GET /api/v1/modems/{id}/firmware`. See the catalogue example above.

### `debug`

Boolean flag that enables verbose `config.LogDebug` statements. Also toggled via `DEBUG=true` environment variable.
