# Development

Use the Go version in [go.mod](go.mod), a C compiler and libc headers for SQLite, GNU Make, Node.js 22 and Git. Release checks also use Bash, Python 3, GNU tar, binutils, curl and Docker Buildx.

```sh
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
go install github.com/securego/gosec/v2/cmd/gosec@v2.30.0
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
make build test
go vet ./...
go test -race ./...
make sec
test/release-tags.sh
```

Add the Go binary directory to PATH. `make generate` regenerates sqlc bindings and license texts. Do not edit the generated files. For an empty inventory use `./docsis-toolkit -c config.yaml.example --web.listen-address=127.0.0.1:8080`. Use the server to render the frontend template.

Keep changes focused. Explain the problem and how you reproduced it. Include a small regression test and update relevant guides. For signal processing, state units, assumptions, reference values and missing-data behavior. Distinguish synthetic, replay and hardware evidence. Never commit credentials, private inventory, device captures or identifiable screenshots.

## Where to work

- `cmd/docsis-toolkit` handles startup, flags, asset hashes and listeners.
- `internal/api` owns the [v1 contract](docs/api.md). Preserve v1.x compatibility. Update callers and curl examples together.
- `internal/modem`, `internal/cmts`, `internal/snmp` and `internal/tftp` handle device operations. Keep capture triggers single-attempt and validate replies.
- `internal/collector` and `internal/db` maintain inventory. Change schema and queries before regenerating.
- `frontend/js/main.js` defines routes and the dynamic page scripts. Update the manifest in `frontend/index.html` with new page assets. Use `js/core/api.js` for transport and `js/core/modem.js` for the selected modem. Dispose charts on navigation. Render device text through textContent.
- Update [third-party notices](THIRD_PARTY_NOTICES.md) when changing browser libraries or fonts. The Go license generator fails on missing module license files.

## Local packaging

On a clean Linux checkout with static libc installed, set VERSION to a preview identifier or a valid version and run the following. Build each architecture on a matching runner.

```sh
export ARCH=$(go env GOARCH) COMMIT=$(git rev-parse HEAD)
export VERSION=$(git rev-parse --short=8 HEAD)
make release
scripts/package.sh
test/smoke.sh
docker build --build-arg VERSION --build-arg COMMIT -t toolkit:local .
test/image.sh toolkit:local
```

The CLI and About show the build version, complete revision, target and Go release. Ordinary source builds default to dev. Go VCS stamping appends a dirty marker for modified checkouts. Source images cannot infer the revision from a context without Git metadata.

## Publication

The [workflow](.github/workflows/ci.yml) runs checks on pull requests and pushes. Main and v-prefixed release tags additionally require race tests, native Linux amd64 and arm64 packaging and startup checks. The runtime uses the tested binaries via a [named Docker build context](https://docs.docker.com/build/ci/github-actions/named-contexts/). Publication requires the upstream GitHub repository and a token allowed to write contents and packages. Each release has two archives and one SHA256SUMS.

| GitHub push | GitHub release | GHCR tags |
| --- | --- | --- |
| main | Rolling prerelease titled main, tag rolling-main | main and sha- plus eight commit characters |
| v1.0.0-rc.1 | Numbered prerelease | 1.0.0-rc.1 only |
| v1.0.0 | Stable release | 1.0.0 plus eligible 1.0, 1 and latest |

Prepare a matching stable heading in [CHANGELOG.md](CHANGELOG.md) before a tag. RCs use that same section. Verify downloaded archives, the multi-platform manifest and registry permissions on an RC before stable publication. Publish a new version for corrections. The publisher refuses existing numbered releases and exact image tags. Moving stable aliases compare numeric versions within each series. GitHub [queues publication jobs](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency). A superseded main build skips publication. GitLab independently pushes its commit SHA and latest on main.

GitHub and GHCR do not support a joint transaction. A failure may leave a draft or an image. Inspect both before intervening. Avoid reusing a published tag. If repository settings enforce immutable releases, check compatibility with the moving rolling preview before enabling it.

Restrict creation of v-prefixed tags to trusted maintainers. Tag a reviewed commit with the workflow you intend to run. After an interrupted publication, compare the draft, archive checksums, image revision and aliases. Finish a matching draft manually or choose a fresh version if the contents differ. Never overwrite an existing numbered image.
