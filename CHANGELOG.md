# Changelog

## v1.1.0

### Diagnostics

- Search cable modem and Broadcom logs on the **Event Logs** page. Filter the CM log by severity or sort by occurrence time. The default order follows descending event index so clock corrections do not reorder entries. (#16)
- Check whether a dip in RxMER overlaps the 400 kHz PHY Link Channel (PLC) or its surrounding 6 MHz block. Compare the mean and minimum PLC MER with the channel average. Excluded tones appear as gaps. (#17)
- Enable **Request debug** in **Activity** to inspect the HTTP method, URL and JSON body and copy a request as a curl command. Commands omit credentials and cookies but include target identifiers. Running a capture command starts a new measurement on each target. (#12)

### API

- Read event logs with GET `/api/v1/modems/{id}/cm-event-log` and GET `/api/v1/modems/{id}/bcm-event-log`.
- RxMER channel data now includes `plc_block_start_hz`, the frequency of the lowest subcarrier in the 6 MHz block. The value is `null` when the position is unavailable or invalid.

## v1.0.0

First stable release for operators troubleshooting DOCSIS 3.0 and newer networks. DOCSIS 2.0 support is limited.

### Diagnostics

- Compare ATDMA and OFDMA in one analyzer. Inspect amplitude, group delay, impulse, echo candidates and OFDMA I/Q. Excluded tones and unavailable measurements leave gaps.
- Switch between modem views without repeating a capture. Retrieval times and activity details distinguish a new result from an earlier reading retained after a failure.
- Choose a downstream constellation order explicitly and see the actual modulation returned on each channel. Receive individual failures in bulk spectrum results.

### Migration from development builds

- Replace unversioned application URLs with `/api/v1`. Read status, RF and ATDMA with GET. Use POST with JSON for spectrum, OFDMA pre-EQ, RxMER and constellation. Move capture options out of query strings. See the API guide linked from the packaged README.
- Update parsers for snake_case keys, explicit units, null readings, per-item errors and HTTP 200 bulk responses. Check each outcome even when the request succeeds.
- Replace the binary and frontend together. Reconcile local settings with the included examples. Firmware is catalogue-only. Old single-technology bookmarks open the unified analyzer without starting a capture.
- Use the stable version tag for reproducible deployments. The rolling preview is now called `main` and uses the GitHub tag `rolling-main`.

### Before enabling captures

Restrict access to trusted operators. Captures write diagnostic controls to devices and uploads require a reachable TFTP destination. Spectrum support varies by firmware. Validate each model in a lab before wide use. Echo distances are estimates and exclusion bands can create apparent reflections.
