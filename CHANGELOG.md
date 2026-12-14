# Changelog

## v1.0.0

First stable release for operators troubleshooting DOCSIS 3.0 and newer networks. DOCSIS 2.0 support is limited.

### Diagnostics

- Compare ATDMA and OFDMA in one analyzer. Inspect amplitude, group delay, impulse, echo candidates and OFDMA I/Q. Excluded tones and unavailable measurements leave gaps.
- Switch between modem views without repeating a capture. Retrieval times and activity details distinguish a new result from an earlier reading retained after a failure.
- Choose a downstream constellation order explicitly and see the actual modulation returned on each channel. Receive individual failures in bulk spectrum results.

### Migration from development builds

- Replace unversioned application URLs with `/api/v1`. Read status, RF and ATDMA with GET. Use POST with JSON for spectrum, OFDMA pre-EQ, RxMER and constellation. Move capture options out of query strings. See the [API guide](https://github.com/npo-oss/docsis-toolkit/blob/main/docs/api.md).
- Update parsers for snake_case keys, explicit units, null readings, per-item errors and HTTP 200 bulk responses. Check each outcome even when the request succeeds.
- Replace the binary and frontend together. Reconcile local settings with the included examples. Firmware is catalogue-only. Old single-technology bookmarks open the unified analyzer without starting a capture.
- Use the stable version tag for reproducible deployments. The rolling preview is now called `main` and uses the GitHub tag `rolling-main`.

### Before enabling captures

Restrict access to trusted operators. Captures write diagnostic controls to devices and uploads require a reachable TFTP destination. Spectrum support varies by firmware. Validate each model in a lab before wide use. Echo distances are estimates and exclusion bands can create apparent reflections.
