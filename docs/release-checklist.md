# First public release

## Required before publication

1. Include the [MIT project license](../LICENSE) and [third-party notices](../THIRD_PARTY_NOTICES.md) in release artifacts. Complete the license inventory for the remaining Go dependencies before publishing binaries.
2. The public repository is `github.com/npo-oss/docsis-toolkit` (module path set), mirrored to an internal GitLab. Prepare a reviewed source snapshot for that repository. Exclude prior Git metadata, deployment configs, database files and journals, PNM captures, temporary exports, and existing image archives. Scan the snapshot and the rebuilt release artifacts for internal names, identifying metadata, and secrets.
3. Use a fresh checkout for CI. Run `make test`, `make build`, an application smoke test with the empty example configuration, and an image smoke test as the nonroot user with persistent SQLite state. Run `make sec` (gosec and govulncheck; CI runs it too) on the release toolchain. The latest source scan found no vulnerabilities with Go 1.27.5, `golang.org/x/net` 0.65.0, and `github.com/klauspost/compress` 1.20.5. Record the Go, sqlc, and image versions used to build the release.
4. Verify a representative CMTS and modem in the lab. Use SNMPv2c (SNMPv3 is not lab-tested, see below). Include collector updates (including a CMTS where a later table fails, which must stop `last_success_timestamp` advancing), and enabled PNM capture paths. Document the tested devices and modes, and require a trusted management network for deployments.

## Open runtime work

| Priority | Finding | Acceptance check |
| --- | --- | --- |
| High | The modem API accepts caller-selected SNMP destinations, and capture requests can send SNMP SET. Cross-site browser requests are now rejected, but there is no authentication by default. Bulk spectrum captures are unlimited by default (decided); operators can cap them with `bulk-spectrum-concurrency` or `?concurrency=`, and every requested modem is reported. | Define the destination policy and require operator access for state-changing requests, or document that the tool belongs on a trusted management network only. |
| Medium | Internal TFTP returns partial bytes to the handler for transfer failures other than exceeding the 32 MiB upload limit (the parsers reject truncated files). Uploads that arrive before the handler starts waiting are now accepted: the filename is registered before the trigger SET. | Verify captures against representative modems, including a lossy link. |
| Low | SNMPv3 is configured in one place for the collector, the API and the modem locator: `security_level` (authPriv by default, authNoPriv, noAuthNoPriv) and `auth_protocol`/`priv_protocol` (SHA/AES by default). It is offered but deliberately untested: the maintainer's setup is SNMPv2c only, and the README says so. Capture sessions use `write_community` and SNMP SET checks the device's error status. | None before release. Record community reports of working SNMPv3 setups. |
| Medium | The spectrum SNMP parser still converts PDUs to text before decoding them. The spectrum file parser has a synthetic-file test; the SNMP spectrum path, pre-EQ and RF math have no fixture tests. | Validate spectrum and pre-EQ results against redistributable or synthetic fixtures before changing measurement formulas or exposing additional controls. |
| Medium | The ATDMA pre-EQ screen loads ECharts 5.6.0 from jsDelivr (pinned, with Subresource Integrity), so it does not render on networks without internet access. | Verify ATDMA pre-EQ on the intended network. If the release bundles ECharts instead, include its notices. |

Firmware recommendations are available. Firmware installation is not implemented. Its UI controls and API route sit behind `firmware-update-enabled`, which is off by default. Publish the release as a management-network tool with the tested workflows and limitations listed in its release notes.
