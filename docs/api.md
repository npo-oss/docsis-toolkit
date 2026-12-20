# HTTP API v1

The commands use curl 7.82 or newer. Set the example targets to equipment you are authorized to query. A GET can cause a live SNMP read. The capture commands issue writes.

```sh
base=http://127.0.0.1:8080/api/v1
cmts=cmts1.example.com
id=192.0.2.10
curl -sS "$base/status"
curl -sS "$base/cmts"
curl -sS "$base/cmts/$cmts/status"
curl -sS "$base/cmts/$cmts/mac-domains"
curl -sS "$base/cmts/modem-tree"
curl -sSG "$base/cmts/modem-tree" --data-urlencode "cmts=$cmts" --data-urlencode 'domain=Md1:0/0.0'
curl -sS "$base/modems/$id/status"
curl -sS "$base/modems/$id/location"
curl -sS "$base/modems/$id/rf-channels"
curl -sS "$base/modems/$id/firmware"
curl -sS "$base/modems/$id/atdma-preeq"
curl -sS "$base/modems/$id/cm-event-log"
curl -sS "$base/modems/$id/bcm-event-log"
curl -sS http://127.0.0.1:8080/metrics
```

Choose one capture at a time for the same modem. The examples below use synchronous requests. Do not retry an uncertain start automatically.

```sh
curl -sS --json '{"setup":{"num_bins_per_segment":128}}' "$base/modems/$id/captures/spectrum"
curl -sS --json '{}' "$base/modems/$id/captures/ofdma-preeq"
curl -sS --json '{}' "$base/modems/$id/captures/ofdm-rxmer"
curl -sS --json '{"modulation_order_offset":0}' "$base/modems/$id/captures/ofdm-constellation"
curl -sS --json '{"modems":["192.0.2.10","192.0.2.11"],"timeout_s":60,"concurrency":2}' "$base/modems/bulk/captures/spectrum"
```

## Inventory and readiness

`GET /status` returns HTTP 200 while starting. `state` changes from `starting` to `ready` when the initial pass ends or times out. This does not guarantee success on every CMTS. Check `started_at`, nullable `last_collection` and [collector metrics](backend.md). The `build` object includes `version`, `commit`, `platform` and `go_version`.

`GET /cmts` lists configured hosts. Host status returns uptime ticks and registration counts. The mac-domains endpoint lists domain interfaces and counts. The modem tree groups inventory by host and MAC domain. Add `?modems=true` to include modem rows or filter by `cmts`. A `domain` requires `cmts`. Use the interface name. The metrics listener may use a separate port.

## Request and response rules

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

Keep the service on a trusted network. Operators can select arbitrary reachable IPs or hostnames. The browser origin check provides no authentication for scripts. Exporter-toolkit or an authenticating reverse proxy may return its own 401 challenge before routing. With `--web.config-metrics-only`, the application listener stays unauthenticated over HTTP. Restrict its reachability separately. When Fetch Metadata is missing, Go checks the Origin host against the request Host for POSTs. Preserve Host, Origin, Sec-Fetch-Site, method, body and path through proxies and allow time for synchronous captures.

### Modem reads

Under `/api/v1/modems/{id}`, use an IP, hostname or MAC. MAC lookup uses the inventory or configured DNS format. GET endpoints are `status`, `location`, `firmware`, `rf-channels`, `atdma-preeq`, `cm-event-log` and `bcm-event-log`. Status includes inventory CMTS and MAC domain fields when known. Only the live location lookup returns `cmts_us_index`, `cmts_us_name` and `last_cm_status_change_ticks` inside `modem_location`. Firmware lists eligible catalogue entries only. RF rows use interface indices. CMTS measurements are optional and matched by nonzero center frequency. The receive delta is relative to the configured target.

### Event logs

`cm-event-log` reads `docsDevEventTable` (RFC 4639) and `bcm-event-log` reads the Broadcom `bfcEventLogTable`. Each returns `modem_id` and `events`, one row per table entry in the modem's order. CM rows carry `index`, `first_time`, `last_time`, `count`, `level` (1 emergency to 8 debug), `event_id` and `text`. Broadcom rows carry the full `index`, `event_type` (OID), `occurrence`, `time` and `text`. A time is `{"text": "2026-12-15T09:05:07.3+01:00"}` as reported, with 0.1 s precision. Without an offset it is modem local time. `issue` explains an invalid or implausible time. `text` is null when the value cannot be decoded. A missing column is null.

An empty `events` list without `unavailable` means the modem reports an empty log. `unavailable` is `Not supported by this modem` when the agent reports the table as unknown, and `No entries available` when the reason is unclear. A refused, timed-out or malformed read returns HTTP 502.

### Spectrum

POST to `/api/v1/modems/{id}/captures/spectrum` with optional `force_tftp` (default false) and `setup`. SNMP returns segment measurements. The file path also supplies PNM metadata. Version 1 files may contain fewer bins than configured. Use the returned points for actual coverage. A file wait expiring returns HTTP 504 for single spectrum requests and `timeout` for the affected bulk item. Each `spectrum_analysis_data` entry contains `spectrum_data` points with `mhz` and `dbmv`.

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

POST to `/api/v1/modems/{id}/captures/ofdm-constellation` or `/api/v1/modems/{id}/captures/ofdm-rxmer`. Configure a reachable TFTP destination first. Each entry in `channels` identifies an `ifindex` and contains measured `data` or an `error` with null data. RxMER points report `index`, `mhz` and `mer_db`. RxMER `data` also carries `plc_block_start_hz`, the PLC 6 MHz block start read from `docsIf31CmDsOfdmChanPlcFreq`. It is `null` when the read fails, the value is zero or off the 1 MHz grid, or the block lies outside the captured subcarriers.

For constellation, `{"modulation_order_offset":0}` selects the lowest order in use per channel. Valid offsets are 0–10. The modem may reject an unavailable order. Use the actual `modulation_order` from the file (DsOfdmModulationType), not the requested offset, to label the chart. The request asks for 8192 samples, and the reported count must match the payload.

Trigger writes are attempted once. After a lost trigger reply or failed transfer the toolkit can stop constellation, RxMER and spectrum file measurements only when the device still reports an active measurement with the same unique filename. Upstream pre-EQ has no documented stop operation. Independent management tools do not share the toolkit's lock.
