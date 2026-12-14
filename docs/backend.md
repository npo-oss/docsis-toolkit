# DOCSIS Toolkit Go Backend Overview

This document explains the Go backend, the runtime lifecycle, and how the configuration, APIs, collectors, and auxiliary services interact.

## Runtime lifecycle

1. `cmd/docsis-toolkit/main.go` parses the `-c` (config) and `-f` (frontend) flags and the exporter-toolkit flags `--web.listen-address`, `--web.read-timeout`, `--web.write-timeout`, `--web.config` and `--web.config-metrics-only` (see Observability below). `--licenses` prints the embedded license texts and exits.
2. `config.LoadConfig` reads `config.yaml`, enabling optional debug logging.
3. The SQLite database is initialised via `db.InitializeDB` and wrapped by `db.NewDBExt` for serialised writes.
4. `collector.RunCollector()` launches in a goroutine. It runs the first collection pass immediately and then one every `cmts-discovery-interval`. The HTTP server does not wait for the first pass: `GET /api/v1/status` reports `"state": "starting"` until it finishes or times out (90 s), then `"ready"`, and the web UI shows a banner in the meantime. A pass that times out keeps running in the background; the next scheduled pass is skipped until it ends, so passes never overlap.
5. If `docsis-toolkit.serve-frontend` is true, the static frontend under the provided path is served at `/`.
6. When `docsis-toolkit.tftp-method` equals `internal`, the embedded TFTP server is started.
7. Prometheus metrics are exposed at `/metrics` and API routers are mounted under `/api/v1/modems/` and `/api/v1/cmts/`.
8. The HTTP server listens on `http-port` (80 when unset or 0), or on `--web.listen-address` when given.

### End-to-end request flow

1. A user issues `curl http://toolkit/api/v1/modems/<id>/status`.
2. The modem router resolves `<id>` to an IP using the configured discovery method—`db` consults the local modem inventory, `dns` builds hostnames, while literal IPs are passed through untouched.
3. The handler builds an SNMP client via `internal/snmp`, pulling credentials from the `default` config block.
4. SNMP GETs retrieve modem state; extra context is pulled from SQLite through `internal/db`.
5. The handler normalises values into JSON and the response is piped through the gzip middleware if the client supports it.
6. Logs record both the request path and any SNMP anomalies for auditing.

This same pattern applies to CMTS endpoints: routers resolve configuration, SNMP helpers perform work, and the DB layer captures long-lived artefacts when needed.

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

Optional firmware catalogue: model identifiers, preferred `current` version, and upgrade paths, used by `GET /api/v1/modems/{id}/firmware`. See the README for the field list.

### `debug`

Boolean flag that enables verbose `config.LogDebug` statements. Also toggled via `DEBUG=true` environment variable.

## API routers

### Status (`internal/api/v1/status.go`)

- `GET /api/v1/status` – always HTTP 200 with `{"state": "starting"|"ready", "started_at": …, "last_collection": … | null}`. `ready` means the first collection pass has ended, even if it failed; `last_collection` is the end of the most recent pass that completed within the timeout. Use `/metrics` for per-CMTS collection health.


### Version 1 contract

Application paths start with `/api/v1`. There are no unversioned aliases. Clients should ignore additional response fields in v1.x. Incompatible changes require a new API version. Live responses use `Cache-Control: no-store`. Use GET for reads and POST for synchronous captures. A browser page change cannot undo an issued device command.

POST accepts one JSON object with `Content-Type: application/json` or an empty body for defaults. The limit is 1 MiB. Omit unspecified fields. Unknown or repeated keys, null input, trailing data and capture query parameters are rejected. Collection fields use arrays. Numeric zero is a reading unless a field documents a sentinel. Preserve missing measurements as gaps. Inventory MACs use uppercase colon notation. Bulk IDs echo the original input. Service timestamps use RFC 3339 and PNM file timestamps use Unix seconds with the `_unix_s` suffix.

An application error looks like `{"code":"invalid_request","message":"modulation_order_offset must be 0–10"}`. Use the HTTP status and code for control flow.

| HTTP | Meaning |
| --- | --- |
| 400, 413, 415 | Invalid input, oversized body, unsupported media type |
| 403, 404, 405 | Cross-site browser request, unknown resource, wrong method (see Allow) |
| 500, 502 | Server failure or failed resolution, discovery or device operation |
| 503, 504 | Offline or busy device, timed-out file operation |

Multi-channel and bulk operations report individual outcomes with HTTP 200, including when every attempted item failed. Inspect each error before using measurements. A failed discovery or setup that prevents the operation itself returns an HTTP error. A missing readiness object means readiness is unknown. An empty successful channel list explains normal unavailability in `unavailable`.

Keep the service on a trusted network. Operators can select arbitrary reachable IPs or hostnames. The browser origin check provides no authentication for scripts. Exporter-toolkit or an authenticating reverse proxy may return its own 401 challenge before routing. With `--web.config-metrics-only`, the application listener stays unauthenticated over HTTP. Restrict its reachability separately. Preserve the request method, body, origin headers and path through proxies and allow time for synchronous captures.

### Modem reads

Under `/api/v1/modems/{id}`, use an IP, hostname or MAC. MAC lookup uses the inventory or configured DNS format. GET endpoints are `status`, `location`, `firmware`, `rf-channels` and `atdma-preeq`. Status includes inventory location when known. Location performs a live CMTS lookup. Firmware lists eligible catalogue entries only. RF rows use interface indices. CMTS measurements are optional and matched by nonzero center frequency. The receive delta is relative to the configured target.

### Spectrum

POST to `/api/v1/modems/{id}/captures/spectrum` with optional `force_tftp` (default false) and `setup`. SNMP returns segment measurements. The file path also supplies PNM metadata. Each `spectrum_analysis_data` entry contains `spectrum_data` points with `mhz` and `dbmv`.

| Setup field | Default | Accepted values |
| --- | ---: | --- |
| inactivity_timeout_s | 60 | 0–86400, zero leaves the analyzer enabled until manually disabled |
| first_segment_center_frequency_hz | 112500000 | Positive unsigned 32-bit |
| last_segment_center_frequency_hz | 1212500000 | Unsigned 32-bit, at least the first center |
| segment_frequency_span_hz | 25000000 | 1000000–900000000 |
| num_bins_per_segment | 128 | 2–2048 |
| window_function | 1 | 0–7 |
| number_of_averages | 4 | 1–1000 |

The modem can reject settings within these ranges. For bulk requests use the same options and a nonempty `modems` array.

```bash
curl --json '{"modems":["192.0.2.10","192.0.2.11"],"timeout_s":30,"concurrency":2}' \
  http://toolkit/api/v1/modems/bulk/captures/spectrum
```

`timeout_s` applies to resolution, queueing and capture together (1–300 seconds, default 30). Keep HTTP timeouts longer. `concurrency` is the maximum number of workers per request (1–300, default 300). The server-wide bulk capture limit applies independently. Cancellation stops queued work. Started uploads may finish after the response. Each ID appears in `results` or `errors`. Results are unordered. Error reasons include `offline`, `unresolved`, `timeout`, `busy`, `duplicate` and `failed`. Only one worker captures each resolved address per request.

### Upstream pre-equalization

`/api/v1/modems/{id}/atdma-preeq` reads enabled ATDMA taps over SNMP. `/api/v1/modems/{id}/captures/ofdma-preeq` starts a PNM upload for each enabled OFDMA channel. Both return `modem_id` and a list named `atdma_pre_eq_data` or `ofdma_pre_eq_data`. The upstream `channel_id` is the CMTS-assigned ID, with 0 for unknown. It can differ from the SNMP interface index.

An empty list with `unavailable` means there was no eligible channel or the readiness object was unavailable. A channel can carry an `error` alongside successful channels in a 200 response. Discovery failures return 502. A busy PNM session returns 503. OFDMA, constellation, MER and spectrum captures share one slot per resolved modem address within the server process. Bulk spectrum reports contention as `busy`.

Both channel types expose `analysis`. Treat JSON `null` as unavailable, including individual samples. Keep gaps in plots.

| Field under `analysis` | Interpretation |
| --- | --- |
| `freq_mhz`, `icfr_db`, `level_dbmv_per_1p6mhz` | Frequency, response relative to mean dB and response referenced to reported Tx. ATDMA uses RMS normalization over the symbol-rate span. OFDMA uses the exported coefficient magnitude. |
| `amplitude`, `group_delay` | Linear fit and residuals. Group delay in ns uses adjacent raw coefficients and its own midpoint frequency axis. |
| `impulse`, `energy`, `echoes` | Peak-relative dB, energy ratios and positive-delay candidates. Indices start at zero. OFDMA uses a circular IFFT after a delay fit across the central 60% of the band. Without adjacent usable tones there, the aligned impulse is unavailable. |

ATDMA adds `tap_metrics` including PPESR and PPTSR, both pre-main over post-main. The linear energies `mte`, `pre_mte`, `post_mte` and `tte` use the modem’s raw coefficient scale. Compare ratios across devices. The ATDMA level estimate weights FFT bins equally.

OFDMA includes raw phase and, when alignment succeeds, processed phase and I/Q. Excluded zero coefficients have no phase. They can create apparent echoes and reduce MTR even for a flat response. An effectively zero aligned mean leaves no main phase reference, so aligned I/Q and the impulse are unavailable. OFDMA transform residue at or below 10⁻¹⁰ of the mean coefficient magnitude is treated as numerical zero. A zero denominator makes the dB ratio unavailable. The Tx overlay assumes a positive reading at most 80 dBmV per 1.6 MHz as a plausibility check. Only compare `cm_reported` metrics when `meas_status` is `sampleReady`.

### Downstream OFDM captures

POST to `/api/v1/modems/{id}/captures/ofdm-constellation` or `/api/v1/modems/{id}/captures/ofdm-rxmer`. Configure a reachable TFTP destination first. Each entry in `channels` identifies an `ifindex` and contains measured `data` or an `error` with null data. RxMER points report `index`, `mhz` and `mer_db`.

For constellation, `{"modulation_order_offset":0}` selects the lowest order in use per channel. Valid offsets are 0–10. The modem may reject an unavailable order. Use the actual `modulation_order` from the file (DsOfdmModulationType), not the requested offset, to label the chart. The request asks for 8192 samples, and the reported count must match the payload.

Trigger writes are attempted once. After a lost trigger reply or failed transfer the toolkit can stop constellation, RxMER and spectrum file measurements only when the device still reports an active measurement with the same unique filename. Upstream pre-EQ has no documented stop operation. Independent management tools do not share the toolkit's lock.

### CMTS router (`internal/api/v1/cmtsRouter.go`)

- Base path: `/api/v1/cmts/`.
- Fetches CMTS-specific configuration via `config.GetCMTSConfig` for hostname-scoped requests.

Endpoints:
- `GET /api/v1/cmts` – list CMTS hostnames from config.
- `GET /api/v1/cmts/modem-tree` – hierarchical view of modems grouped by CMTS and mac-domain.
  - Optional query params to narrow scope:
    - `cmts`: hostname (e.g. `cmts1.example.com`)
    - `domain`: MAC domain interface name (`ifName`) for the CMTS (for example `Md1:0/0.0`)
  - Examples:
    - Inventory summary for all CMTSs: `GET /api/v1/cmts/modem-tree`. Add `?modems=true` for modem rows.
    - Specific CMTS: `GET /api/v1/cmts/modem-tree?cmts=cmts1.example.com`
    - Specific domain: `GET /api/v1/cmts/modem-tree?cmts=cmts1.example.com&domain=Md1:0/0.0`
- `GET /api/v1/cmts/{hostname}/status` – `CMTSStatusResponse` with uptime and modem registration counts.
- `GET /api/v1/cmts/{hostname}/mac-domains` – mac-domain interfaces on a CMTS with modem counts.

## Using the API

All endpoints speak JSON and require no authentication by default. Typical workflows:

- Inspect modem health:
  ```bash
  curl http://toolkit/api/v1/modems/AA:BB:CC:DD:EE:FF/status | jq
  ```
- Trigger a spectrum capture and force the toolkit to request data via TFTP:
  ```bash
  curl --json '{"force_tftp":true}' http://toolkit/api/v1/modems/aa:bb:cc:dd:ee:ff/captures/spectrum \
    -H 'Accept-Encoding: gzip' | gunzip | jq '.spectrum_analysis_data[0].spectrum_data[0:5]'
  ```
- Review CMTS registration counts before maintenance:
  ```bash
  curl http://toolkit/api/v1/cmts/cmts01/status | jq '.modem_count.operational'
  ```

The API is stateless; persist any long-lived results on your side or consult the SQLite database that collectors populate. Response structs are defined in `internal/modem` and `internal/cmts`.

## Background collectors

`internal/collector/collector.go` orchestrates periodic CMTS data collection:

- `RunCollector` schedules `CollectorWithTimeout` using a ticker set to `cmts-discovery-interval`.
- `CollectorWithTimeout` stops waiting for a pass after 90 s; the pass keeps running and the next one is skipped until it ends.
- `Collector` loops through configured CMTS hostnames concurrently, retrieving modem lists and related SNMP tables (interface, DS/US channel, channel mapping). A failure in any of these phases keeps `last_success_timestamp` from advancing for that CMTS.
- Each modem and table is stored via thread-safe helpers in `internal/db/db_ext.go`.
- `CollectModemSysDescr` then reads `sysDescr` from every modem with a known IP (128 workers, 1 s timeout, no retries) and stores vendor, model and hardware and software versions for the modem tree.
- After collecting, stale modem and interface records are pruned based on `cmts-discovery-cleanup-hours`.

## Observability and Metrics

The backend exposes a consolidated Prometheus endpoint at `/metrics`. Every metric uses the `dt_` prefix, split into logical subsystems so you can filter dashboards by component.

The HTTP server itself is fronted by Prometheus exporter-toolkit. By default it honours `docsis-toolkit.http-port`, but you can override the bind address or apply TLS/basic-auth by supplying `--web.listen-address` and a web configuration file via `--web.config`. Set `--web.config-metrics-only` to restrict those settings to the `/metrics` endpoint while serving API/Frontend traffic on the plain http-port. When no `--web.listen-address` is supplied in this mode, metrics are served on `:9090` by default. A starter file is available at `web-config.example.yml`.

### CMTS collector (`dt_cmtscollector_*`)
- `dt_cmtscollector_cycle_duration_seconds` (histogram, `cmts`) – wall-clock runtime per CMTS sweep.
- `dt_cmtscollector_phase_duration_seconds` (histogram, `cmts`, `phase`) – timings for SNMP sub-phases (`modem_list`, `if_table`, `ds_channel_table`, `us_channel_table`, `channel_mapping`).
- `dt_cmtscollector_phase_errors_total` (counter, `cmts`, `phase`) – failures during each SNMP phase.
- `dt_cmtscollector_channels_processed_total` (counter, `cmts`, `direction`) – number of downstream/upstream channels written to the DB.
- `dt_cmtscollector_channel_mappings_processed_total` (counter, `cmts`) – channel mapping rows persisted.
- `dt_cmtscollector_modems_processed_total` (counter, `cmts`) – modems upserted in a run.
- `dt_cmtscollector_active_modems` (gauge, `cmts`) – modem count observed in the most recent pass.
- `dt_cmtscollector_last_success_timestamp` (gauge, `cmts`) – Unix timestamp of the last fully completed CMTS run.
- `dt_cmtscollector_timeout_total` (counter) – collections aborted by the 90s watchdog.
- `dt_cmtscollector_inflight_collectors` (gauge) – concurrent CMTS goroutines.
- `dt_cmtscollector_cleanup_duration_seconds` (histogram, `task`) – time spent purging stale modems/interfaces.
- `dt_cmtscollector_cleanup_deleted_total` (counter, `task`) – rows removed during cleanup.
- `dt_cmtscollector_cleanup_errors_total` (counter, `task`) – cleanup failures.
- `dt_cmtscollector_db_errors_total` (counter, `operation`) – database write failures during collection.

### API layer (`dt_api_*`)
- `dt_api_requests_total` (counter, `route`, `method`, `status`) – request volume and response codes for `/api/v1/modems` and `/api/v1/cmts`.
- `dt_api_request_duration_seconds` (histogram, `route`, `method`, `status`) – request latency.
- `dt_api_response_size_bytes` (histogram, `route`, `method`, `status`) – response payload size before compression.
- `dt_api_requests_in_flight` (gauge, `route`, `method`) – live requests per route.
- `dt_api_dns_resolution_duration_seconds` (histogram, `nameserver`, `result`) – modem DNS lookup timings.
- `dt_api_dns_resolution_errors_total` (counter, `nameserver`) – DNS failures after retry exhaustion.

### SNMP client (`dt_snmp_*`)
- `dt_snmp_requests_total` (counter, `operation`, `result`) – total SNMP operations (`connect`, `get`, `set`, `walk`, `bulk_get`).
- `dt_snmp_request_duration_seconds` (histogram, `operation`, `result`) – latency per SNMP call.

### TFTP (`dt_tftp_*`)
- `dt_tftp_uploads_total` (counter, `result`) – uploads received by the internal server.
- `dt_tftp_upload_duration_seconds` (histogram, `result`) – time to receive uploads.
- `dt_tftp_upload_size_bytes` (histogram, `result`) – uploaded file size distribution.
- `dt_tftp_wait_results_total` (counter, `result`) – success vs. timeout outcomes while waiting for files.
- `dt_tftp_fetch_duration_seconds` / `dt_tftp_fetch_size_bytes` (histogram, `method`, `result`) – toolkit-side fetch performance for `internal`, `local`, or `http` retrieval modes.

### Database layer (`dt_system_db_*`)
- `dt_system_db_queries_total` (counter, `operation`, `result`) – executed SQLite mutations.
- `dt_system_db_query_duration_seconds` (histogram, `operation`, `result`) – duration of the same operations.
- `dt_system_db_size_bytes` (gauge) – current size of the SQLite file on disk.

To scrape locally:

```bash
curl -s http://localhost:8080/metrics | grep '^dt_'
```

The collector, DNS, and database metrics can be used to alert on slow polls, resolution failures, and persistent database errors.

## SNMP helpers

`internal/snmp/snmp.go` wraps `gosnmp` with configuration-aware setup:

- `NewSNMPClient` chooses SNMPv2c or v3, sets timeouts, and handles authentication/privacy options through `ApplySNMPv3`, which the modem locator uses too. `NewSNMPWriteClient` uses `write_community` for sessions that send SETs.
- `SNMPSet`, `SNMPGet`, `SNMPWalk`, and `SNMPBulkGet` provide typed access methods with debug logging.

## Database layer

The backend uses SQLite with SQLC-generated query code under `internal/db`. `db_ext.go` wraps the generated methods with a mutex for serialising writes from concurrent collectors.

Key tables (introspect via `sqlite3 docsis-toolkit.db '.schema'`):
- `cmts_modems` – modem inventory with CMTS association, last-seen timestamps, and MAC/IPv4 details.
- `cmts_if_table` – CMTS interface names, used to render upstream/downstream labels in the UI.
- `cmts_ds_ch_table` / `cmts_us_ch_table` – downstream and upstream channel data (power, frequency, modulation).
- `cmts_us_ds_md_mapping` – mapping between upstream and downstream channels and MAC domains.
- `modem_sysdescr` – vendor, model and hardware and software versions parsed from each modem's `sysDescr`.

Collectors call `InsertOrUpdate*` helpers every cycle; stale rows are removed according to `cmts-discovery-cleanup-hours`. You can run ad-hoc queries while the server is live—the mutex ensures write serialisation without blocking readers for long periods.

## Embedded TFTP server

When `tftp-method` is `internal`:

- `internal/tftp/capture.go` starts the embedded server using `github.com/pin/tftp` on UDP port 69.
- Only filenames of pending captures are accepted. Handlers register the filename with `tftp.ExpectPNMFile` before the SNMP SET that triggers the upload, so an upload that beats the SET reply is still accepted.
- Files stream into memory with a 32 MiB limit per upload. An upload that exceeds the limit is aborted and the handler receives an error. The wait times out after 100 seconds.
- The `tftp-server` IP is exposed to modems so they can reach the internal server.

Operational guidance:
- Open UDP/69 on the host or configure port forwarding so modems can send files back.
- Ensure NAT rules preserve the source IP if you use it for auditing; the server trusts any host but only honours expected filenames.
- The toolkit never writes PNM files to disk when using the internal server.

Alternate methods:

- `local` – the application reads generated PNM data from `./pnm` once the file size is unchanged on two consecutive 100 ms polls, i.e. for 200 ms (10 s limit).
- `http` – files are downloaded into memory from `http://<tftp-server>/<filename>` (10 s per attempt, retried for up to 60 s, 32 MiB limit). Nothing is written to disk.

Capture handlers open their SNMP session with `snmp.NewSNMPWriteClient`, which uses `write_community` for SNMPv1/v2c. `snmp.SNMPSet` returns an error when the device answers with a non-zero error status.

## Troubleshooting quick reference
- **DNS resolution fails repeatedly** – verify `docsis-toolkit.nameservers` points at resolvers that can reach modem PTR/A records. Use `dig @nameserver modem.example` from the host to confirm.
- **SNMP connection errors** – check community strings or SNMPv3 credentials in the `default`/`cmts` blocks. Firewalls commonly block UDP/161; test with `snmpwalk -v2c -c community host sysDescr`.
- **Collector timeout warnings** – increase `cmts-discovery-interval` or the collector timeout constant if CMTS responses are slow; alternatively reduce `MaxRepetitions` in `internal/snmp` for lightweight polling.
- **TFTP transfers hang** – confirm the configured `tftp-server` IP is reachable from modems over UDP/69. Inspect debug logs for permission errors for unexpected filenames.
- **Database appears stale** – the toolkit purges entries older than `cmts-discovery-cleanup-hours`. Lower the value for aggressive cleanup or raise it if modems frequently flap.
