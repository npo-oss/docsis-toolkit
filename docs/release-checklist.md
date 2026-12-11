# First public release

## Required before publication

1. Confirm the logo's provenance or replace it. Include the [MIT project license](../LICENSE) and [third-party notices](../THIRD_PARTY_NOTICES.md) in release artifacts. Complete the license inventory for the remaining Go dependencies before publishing binaries.
2. Select the public repository and use its canonical path in `go.mod` and the Go imports. Prepare a reviewed source snapshot for that repository. Exclude prior Git metadata, deployment configs, database files and journals, PNM captures, temporary exports, and existing image archives. Scan the snapshot and the rebuilt release artifacts for internal names, identifying metadata, and secrets.
3. Use a fresh checkout for CI. Run `make test`, `make build`, an application smoke test with the empty example configuration, and an image smoke test as the nonroot user with persistent SQLite state. Run `govulncheck ./...` on the release toolchain. The latest source scan found no vulnerabilities with Go 1.27.5, `golang.org/x/net` 0.65.0, and `github.com/klauspost/compress` 1.20.5. Record the Go, sqlc, and image versions used to build the release.
4. Verify a representative CMTS and modem in the lab. Include an SNMPv3 profile, collector updates, and enabled PNM capture paths. Document the tested devices and modes, and require a trusted management network for deployments.

## Open runtime work

| Priority | Finding | Acceptance check |
| --- | --- | --- |
| High | The modem API accepts caller-selected SNMP destinations, and capture requests can send SNMP SET. Bulk spectrum captures have no request or concurrency limit. | Define the destination policy, require operator access for state-changing requests, limit bulk work, and return a result for each requested modem. |
| High | Internal TFTP starts waiting after the capture trigger and returns partial bytes to the handler for transfer failures other than exceeding the 32 MiB upload limit. | Evaluate timing changes against representative modems before changing the capture flow. |
| High | The collector reports a timeout while the earlier run is still active. Its success metric misses failures in phases after modem discovery. | Exercise a slow or partially failing collection and verify that cycles do not overlap and reported health reflects failed phases. |
| High | The SNMP client and modem locator configure SNMPv3 independently. The main client always uses `authPriv`, `write_community` is unused, and SNMP SET does not check the device's error status. | Test device responses and the supported authentication modes. Publish the exact credentials and protocols each operation uses. |
| Medium | Forward DNS always uses the first server, and resolver addresses are assembled in a form that breaks IPv6. | Verify multiple configured resolvers and IPv6 server addresses for forward and reverse lookups. |
| Medium | The spectrum SNMP parser still converts PDUs to text before decoding them. PNM format and RF math coverage remains thin. | Validate spectrum and pre-EQ results against redistributable or synthetic fixtures before changing measurement formulas or exposing additional controls. |
| Medium | The ATDMA pre-EQ screen loads ECharts 5.6.0 from jsDelivr (pinned, with Subresource Integrity), so it does not render on networks without internet access. | Verify ATDMA pre-EQ on the intended network. If the release bundles ECharts instead, include its notices. |

Firmware recommendations are available. Firmware installation is not implemented. Its UI controls and API route sit behind `firmware-update-enabled`, which is off by default. Publish the release as a management-network tool with the tested workflows and limitations listed in its release notes.
