# DOCSIS Toolkit

Inspect a modem’s live RF channels, compare upstream pre-equalization and look for downstream rolloff across a MAC domain. The Go service collects CMTS inventory in SQLite and serves a browser UI, JSON API and Prometheus metrics.

Designed for DOCSIS 3.0 and newer networks with limited 2.0 support. Some measurements depend on DOCSIS 3.1 PNM and modem firmware.

![Rolloff Explorer, downstream spectrum, OFDM RxMER and upstream pre-equalization with synthetic data](docs/screenshots/overview.png)

More in the [screenshots](docs/screenshots.md).

**Run on a trusted management network.** The default listener has no authentication. A client can choose reachable addresses and initiate SNMP writes for captures. Limit network access and protect the whole application before connecting devices.

## First run

Download the Linux archive for your CPU and SHA256SUMS from [Releases](https://github.com/npo-oss/docsis-toolkit/releases). From the directory containing both files, substitute the actual archive name.

```sh
set -e
archive=docsis-toolkit-v1.0.0-linux-amd64.tar.gz
grep -F "  ./$archive" SHA256SUMS | sha256sum --check -
dir=${archive%.tar.gz}
mkdir "$dir"
tar -xzf "$archive" --strip-components=1 -C "$dir"
cd "$dir"
cp -n config.yaml.example config.yaml
./docsis-toolkit --version
./docsis-toolkit --web.listen-address=127.0.0.1:8080
```

Open [localhost:8080](http://127.0.0.1:8080). The example starts with an empty inventory. Keep the frontend beside the binary and the working directory writable. Review the [configuration guide](docs/configuration.md) before entering SNMP credentials.

## Operator guides

| Task | Guide |
| --- | --- |
| Install from an archive, source or GHCR | [Installation](docs/installation.md) |
| Connect a CMTS, configure uploads and protect the listener | [Configuration](docs/configuration.md) |
| Inspect a modem and compare captures | [Using the toolkit](docs/usage.md) · [Screenshots](docs/screenshots.md) |
| Interpret plots, units and limitations | [Diagnostics](docs/diagnostics.md) |
| Call every v1 endpoint with curl | [API](docs/api.md) |
| Monitor collection and troubleshoot | [Operations](docs/backend.md) |
| Build, test and prepare releases | [Contributing](CONTRIBUTING.md) |

See the [changelog](CHANGELOG.md) for migration from development builds. The [online repository](https://github.com/npo-oss/docsis-toolkit) contains the full guides and screenshots.

## License

DOCSIS Toolkit is written by Niklas Polte and released under the [MIT License](LICENSE). Bundled browser assets keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). The license texts of all Go code compiled into the binary are embedded at build time; `docsis-toolkit --licenses` prints them.
