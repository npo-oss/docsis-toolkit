# DOCSIS Toolkit

DOCSIS Toolkit is a self-hosted web UI and REST API for troubleshooting DOCSIS cable plants. It polls your CMTSs over SNMP to build a modem inventory. It reads live RF data from cable modems and triggers Proactive Network Maintenance (PNM) captures such as spectrum, MER, constellation and pre-equalization. Results are shown as interactive charts.

It ships as a single Go binary with an embedded SQLite database and Prometheus metrics.

![Rolloff Explorer, downstream spectrum, OFDM MER and OFDMA pre-equalization](docs/screenshots/overview.png)

More in the [screenshots](docs/screenshots.md).

> **Scope:** DOCSIS Toolkit is a tool for a trusted management network. The API has no authentication by default, accepts operator-supplied modem addresses, and can send SNMP SET requests to start captures. Read [Security](#security) before you deploy it.

## Features

| Area | What you get |
| --- | --- |
| **CMTS** | Modem tree per CMTS and MAC domain, registration counts, and a Rolloff Explorer that runs bulk downstream spectrum captures across a MAC domain. |
| **Modem status** | sysDescr, software version, serial number, registration state, and last-known CMTS and MAC domain location. |
| **RF channels** | Downstream and upstream channel power, SNR, modulation and lock status. |
| **PNM captures** | Downstream spectrum analyzer, OFDM MER, OFDM constellation, OFDMA and ATDMA upstream pre-equalization (with group delay and amplitude ripple). |
| **Firmware** | Recommends firmware versions from a catalogue you define. Installing firmware is not implemented yet; its UI controls stay hidden unless `firmware-update-enabled` is set. |
| **Operations** | Prometheus `/metrics`, optional TLS and basic auth through [exporter-toolkit](https://github.com/prometheus/exporter-toolkit). |

## Quick start

All options below start the UI with an empty CMTS list, so you can look around before you connect real devices.

### Option A: Docker

```bash
git clone https://github.com/npo-oss/docsis-toolkit.git && cd docsis-toolkit
cp config.yaml.example config.yaml
docker build -t docsis-toolkit .
docker run --rm \
  -p 127.0.0.1:8080:8080 \
  -v "$PWD/config.yaml:/opt/config.yaml:ro" \
  -v docsis-toolkit-data:/data \
  docsis-toolkit
```

Open <http://127.0.0.1:8080>.

- `/data` holds the SQLite database and, for the `local` TFTP method, the `pnm/` capture directory. A bind-mounted directory must be writable by UID/GID `65532`.
- With the `internal` TFTP method, also publish the TFTP port: `-p 69:69/udp`.
- Match the container port to `docsis-toolkit.http-port` in your config.

### Option B: Release binary

Download a Linux archive (amd64 or arm64) from [Releases](https://github.com/npo-oss/docsis-toolkit/releases): a tagged version, or `latest` for the newest build from `main`. The binary is statically linked and runs on any Linux distribution.

```bash
tar -xzf docsis-toolkit-<version>-linux-amd64.tar.gz && cd docsis-toolkit-<version>-linux-amd64
cp config.yaml.example config.yaml
./docsis-toolkit -c config.yaml -f frontend
```

The UI is at <http://localhost:8080>; the database is created in the working directory. With the `internal` TFTP method the binary needs permission to bind UDP port 69.

### Option C: Build from source

Requirements:

- Go 1.27.5 or newer, with CGO enabled and a C compiler (for the SQLite driver).
- [sqlc](https://sqlc.dev) v1.30.0 (generates the database code).

```bash
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
export PATH="$(go env GOPATH)/bin:$PATH"

make build                                   # runs sqlc generate, then go build
cp config.yaml.example config.yaml
./docsis-toolkit -c config.yaml -f frontend
```

Open <http://localhost:8080>. The database (`docsis-toolkit.db` plus WAL files) is created in the working directory, which must be writable.

## Connecting your network

Edit `config.yaml`. A minimal working setup looks like this:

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

SNMPv3 is supported (`security_level`: `authPriv` by default, `authNoPriv` or `noAuthNoPriv`; protocols SHA/AES by default, MD5/DES optional) but untested: the maintainer's network is SNMPv2c only. It should work; reports either way are welcome.

Restart the toolkit. The UI is available immediately while the collector polls each CMTS in the background. A banner shows until the first pass finishes, and `GET /api/status` reports `starting` until then and `ready` afterwards. Inventory from earlier runs stays available in the meantime.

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

Spectrum captures over SNMP do not need TFTP. Add `?force_tftp=true` to request a file-based capture instead.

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

`docsis-toolkit.firmware-update-enabled` (default `false`) shows the firmware update controls in the web UI and enables `POST /api/modem/{id}/updateFW`. The update backend is not implemented yet, so the endpoint answers `501 Not Implemented` when the toggle is on and `404` when it is off. Leave the toggle off in production.

The full field reference is in [docs/backend.md](docs/backend.md#configuration-reference).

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
| `--licenses` | | Print the licenses of docsis-toolkit, the Go standard library and every compiled-in module, then exit. |

Set `debug: true` in the config or `DEBUG=true` in the environment for verbose logging.

## Using the API

Everything the UI shows is available as JSON under `/api`:

```bash
# Modem status by MAC, IP or hostname
curl -s http://localhost:8080/api/modem/AA:BB:CC:DD:EE:FF/status

# Downstream RF channels
curl -s http://localhost:8080/api/modem/192.0.2.50/rfchannel

# Spectrum capture with custom range
curl -s "http://localhost:8080/api/modem/192.0.2.50/spectrum?first_segment_center_frequency_hz=258000000&last_segment_center_frequency_hz=858000000"

# CMTS inventory
curl -s http://localhost:8080/api/cmts/cmtslist
curl -s "http://localhost:8080/api/cmts/modem-tree?cmts=cmts1.example.com"
```

| Endpoint | Purpose |
| --- | --- |
| `GET /api/modem/{id}/status` | Modem status and CMTS location |
| `GET /api/modem/{id}/location` | CMTS, MAC domain and upstream the modem is registered on, looked up live on the CMTSs |
| `GET /api/modem/{id}/rfchannel` | Downstream and upstream channel data |
| `GET /api/modem/{id}/spectrum` | Downstream spectrum capture |
| `GET /api/modem/{id}/ofdmdsmer` | OFDM downstream MER (PNM) |
| `GET /api/modem/{id}/ofdmconst` | OFDM constellation (PNM) |
| `GET /api/modem/{id}/ofdmapreeq` | OFDMA upstream pre-EQ (PNM) |
| `GET /api/modem/{id}/atdmapreeq` | ATDMA upstream pre-EQ (SNMP) |
| `GET /api/modem/{id}/avaliableFW` | Firmware recommendations |
| `POST /api/modem/bulk/spectrum` | Spectrum captures for many modems (`?timeout=`, `?concurrency=`); every modem is reported in `results` or `errors` |
| `GET /api/cmts/cmtslist` | Configured CMTSs |
| `GET /api/cmts/modem-tree` | Modems by CMTS and MAC domain (`?cmts=`, `&domain=`) |
| `GET /api/cmts/{hostname}/status` | CMTS uptime and registration counts |
| `GET /api/cmts/{hostname}/macdomainlist` | MAC domains with modem counts |
| `GET /api/status` | `starting` until the first collection pass ends, then `ready` (always HTTP 200) |
| `GET /metrics` | Prometheus metrics |

Parameters, response shapes and metric names are documented in [docs/backend.md](docs/backend.md).

## Tested hardware

Tested by the maintainer over SNMPv2c.

**CMTS**
- Cisco uBR10k, PRE4 (MC20x20)
- Harmonic cOS Cloud-Native v3.18+

**Cable modems** (DOCSIS 3.0 to 4.0)

| Vendor | Models |
| --- | --- |
| AVM | FRITZ!Box 6360, 6430, 6490, 6590, 6591, 6660, 6670, 6690, 6690 Pro |
| Arris / CommScope | TG3442S, TG3442DE, TG6441, TG6442, TM822S, TM3402B, CM3500B, TG2492-85 |
| Technicolor / Vantiva | TC4400-EU, CGA4233, CGA4236, CGA437A, CGA2121, TC7200.20, TC7200.U, TC7230, some older Thomson models |
| Sagemcom | F@st 3893e, 3896, 3897, 3994 (DOCSIS 4.0) |
| Compal | CH7465LG, CH7467CE, CH7485e |
| Axing | CMO 1-01 (not tested thoroughly) |

Broadcom- and MaxLinear-based modems generally work. **Known issue:** downstream spectrum capture fails on newer Puma 7 based DOCSIS 3.1 devices, including all DOCSIS 3.1 FRITZ!Box models and Arris DOCSIS 3.1 models, after a change in the Puma 7 SDK. Apart from that, no major compatibility issues are known.

## Security

- Run the toolkit only on a trusted management network and limit access to authorized operators.
- Any client that reaches the API can make the toolkit query a modem address of its choice. PNM endpoints send SNMP SET requests to start captures.
- The API rejects requests a browser sends on behalf of another website (based on the `Sec-Fetch-Site` header), so links or images on other pages cannot trigger captures. Non-browser clients such as `curl` are not affected.
- Use `--web.config` for TLS and basic auth, or put the toolkit behind an authenticating reverse proxy.
- Keep `config.yaml` private, because it contains SNMP credentials.

### Known limitations

- OFDMA impulse and echo estimates can include sidelobes from excluded subcarriers. Profile changes and exclusion bands still need field validation.
- ATDMA pre-EQ is analysed only while the modem reports `docsIfUpChannelPreEqEnable` as true, because the coefficients are only valid then. A channel with pre-EQ disabled, or a modem that does not implement the object, shows an error for that channel instead of curves.
- Firmware installation is not implemented; see [Firmware catalogue](#firmware-catalogue-optional).
- SNMPv3 and the Puma 7 spectrum issue are described in [Connecting your network](#connecting-your-network) and [Tested hardware](#tested-hardware).

## Development

```bash
make generate   # regenerate internal/db from schema.sql and queries.sql (sqlc)
make test       # generate + go test ./... + frontend tests (needs Node.js 20+)
make build      # generate + build ./docsis-toolkit
make sec        # gosec + govulncheck (install both first)
make release    # static Linux binary as used for release archives (needs a static libc)
go fmt ./...
```

| Path | Contents |
| --- | --- |
| `cmd/docsis-toolkit/` | Entry point, HTTP server and flags |
| `config/` | Configuration loading |
| `internal/api/` | HTTP routers for `/api/modem` and `/api/cmts` |
| `internal/modem/`, `internal/cmts/` | SNMP and PNM handlers and parsers |
| `internal/collector/` | Background CMTS and modem collectors |
| `internal/db/` | SQLite schema and queries (Go code generated by sqlc) |
| `internal/snmp/`, `internal/tftp/`, `internal/mib/` | Protocol helpers and OID definitions |
| `frontend/` | Static Bootstrap and vanilla JS UI, see [frontend/Readme.md](frontend/Readme.md) |
| `docs/` | Backend reference |

When you add or change a handler, update [docs/backend.md](docs/backend.md) as well.

Releases: every push to `main` refreshes the `latest` pre-release. Pushing a tag such as `v1.0.0` publishes a release with generated notes and Linux amd64 and arm64 archives.

Contributions are welcome. Open an issue to discuss larger changes. Include `go test ./...` results and, for RF or PNM changes, the device or fixture you validated against.

## License

DOCSIS Toolkit is written by Niklas Polte and released under the [MIT License](LICENSE). Bundled browser assets keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). The license texts of all Go code compiled into the binary are embedded at build time; `docsis-toolkit --licenses` prints them.
