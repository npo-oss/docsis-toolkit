# Operating DOCSIS Toolkit

See [installation](installation.md), [configuration](configuration.md) and [the v1 contract](api.md). Startup opens the SQLite database in the working directory, launches collection and serves the UI while the first pass runs. The optional internal TFTP listener must start before HTTP becomes available.

## Background collectors

`internal/collector/collector.go` orchestrates periodic CMTS data collection:

- `RunCollector` schedules `CollectorWithTimeout` using a ticker set to `cmts-discovery-interval`.
- `CollectorWithTimeout` stops waiting for a pass after 90 s; the pass keeps running and the next one is skipped until it ends.
- `Collector` loops through configured CMTS hostnames concurrently, retrieving modem lists and related SNMP tables (interface, DS/US channel, channel mapping). A failure in any of these phases keeps `last_success_timestamp` from advancing for that CMTS.
- Each modem and table is stored via thread-safe helpers in `internal/db/db_ext.go`.
- `CollectModemSysDescr` then reads `sysDescr` from every modem with a known IP (128 workers, 1 s timeout, no retries) and stores vendor, model and hardware and software versions for the modem tree.
- After collecting, stale modem and interface records are pruned based on `cmts-discovery-cleanup-hours`.

## Observability and Metrics

The backend exposes a consolidated Prometheus endpoint at `/metrics`. Each toolkit metric uses the `dt_` prefix, split into logical subsystems so you can filter dashboards by component.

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
- `dt_cmtscollector_timeout_total` (counter) – collections still running after the 90 s watchdog expires.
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
- `dt_tftp_wait_results_total` (counter, `result`) – internal upload waits grouped by success, timeout, canceled or too_large.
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

## Canceled captures

When a client disconnects or a bulk deadline expires, the server cancels pending spectrum, constellation and RxMER file waits. A missing file or an unconfirmed trigger can also start cleanup. The server reads the running flag and unique filename together. Only a matching active capture permits a single stop attempt, with a four-second cleanup budget. A modem may reject the stop. Check readiness before retrying.

OFDMA pre-EQ has no corresponding stop operation. After a confirmed trigger the server keeps the modem slot until the upload arrives or the file wait ends, even if the client disconnects. Other PNM operations on that address may report busy during this interval.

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
- **DNS resolution fails repeatedly** – verify `docsis-toolkit.nameservers` points at resolvers that can reach modem A and AAAA records. Use `dig @nameserver modem.example` from the host to confirm.
- **SNMP connection errors** – check community strings or SNMPv3 credentials in the `default`/`cmts` blocks. Firewalls commonly block UDP/161; test with `snmpwalk -v2c -c community host sysDescr`.
- **Collector timeout warnings** – increase `cmts-discovery-interval` or the collector timeout constant if CMTS responses are slow; alternatively reduce `MaxRepetitions` in `internal/snmp` for lightweight polling.
- **TFTP transfers hang** – confirm the configured `tftp-server` IP is reachable from modems over UDP/69. Inspect debug logs for permission errors for unexpected filenames.
- **Database appears stale** – the toolkit purges entries older than `cmts-discovery-cleanup-hours`. Lower the value for aggressive cleanup or raise it if modems frequently flap.
